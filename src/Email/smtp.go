package email

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"time"

	setting "email-send-API/src/Setting"
	"email-send-API/src/database"
)

type SMTPClient struct {
	Configuration *setting.Config
	mu            sync.Mutex
	closed        bool
	done          chan struct{}
	idle          chan *smtp.Client
	slots         chan struct{}
}

// NewSMTPClient crée un nouveau client SMTP avec la configuration fournie.
func NewSMTPClient(cfg *setting.Config) *SMTPClient {
	poolSize := 5
	if cfg != nil && cfg.SMTPPoolSize > 0 {
		poolSize = cfg.SMTPPoolSize
	}
	return &SMTPClient{
		Configuration: cfg,
		done:          make(chan struct{}),
		idle:          make(chan *smtp.Client, poolSize),
		slots:         make(chan struct{}, poolSize),
	}
}

// SendEmail envoie un email avec les destinataires et pièces jointes fournis.
func (client *SMTPClient) SendEmail(
	destinataires []string,
	cc []string,
	bcc []string,
	subject string,
	body string,
	contentType string,
	attachments []database.PieceJointe,
) (sendErr error) {
	if client == nil || client.Configuration == nil {
		return fmt.Errorf("configuration SMTP absente")
	}

	cfg := client.Configuration
	host := strings.TrimSpace(cfg.SMTPHost)
	if host == "" {
		return fmt.Errorf("SMTP_HOST est requis")
	}
	if cfg.SMTPPort < 1 || cfg.SMTPPort > 65535 {
		return fmt.Errorf("SMTP_PORT invalide")
	}

	from, err := mail.ParseAddress(cfg.SMTPFrom)
	if err != nil {
		return fmt.Errorf("adresse expéditeur invalide : %w", err)
	}
	if strings.ContainsAny(subject, "\r\n") {
		return fmt.Errorf("objet email invalide")
	}

	normalizedContentType := strings.ToUpper(strings.TrimSpace(contentType))
	if normalizedContentType != "TEXT" && normalizedContentType != "HTML" {
		return fmt.Errorf("type de contenu invalide : TEXT ou HTML attendu")
	}

	recipients, err := parseRecipients("destinataire", destinataires)
	if err != nil {
		return err
	}
	ccRecipients, err := parseRecipients("copie", cc)
	if err != nil {
		return err
	}
	bccRecipients, err := parseRecipients("copie cachée", bcc)
	if err != nil {
		return err
	}

	message, err := buildMIMEMessage(
		from,
		recipients,
		ccRecipients,
		subject,
		body,
		normalizedContentType,
		attachments,
	)
	if err != nil {
		return fmt.Errorf("construction du message impossible : %w", err)
	}

	connection, err := client.acquireConnection()
	if err != nil {
		return err
	}
	defer func() {
		if sendErr != nil {
			client.discardConnection(connection)
			return
		}
		client.releaseConnection(connection)
	}()
	if err := connection.Mail(from.Address); err != nil {
		return fmt.Errorf("erreur définition expéditeur : %w", err)
	}

	envelopeRecipients := make([]*mail.Address, 0, len(recipients)+len(ccRecipients)+len(bccRecipients))
	envelopeRecipients = append(envelopeRecipients, recipients...)
	envelopeRecipients = append(envelopeRecipients, ccRecipients...)
	envelopeRecipients = append(envelopeRecipients, bccRecipients...)

	for _, recipient := range envelopeRecipients {
		if err := connection.Rcpt(recipient.Address); err != nil {
			return fmt.Errorf("erreur définition du destinataire %q : %w", recipient.Address, err)
		}
	}

	writer, err := connection.Data()
	if err != nil {
		return fmt.Errorf("impossible de préparer le message : %w", err)
	}
	n, err := writer.Write(message)
	if err != nil {
		_ = writer.Close()
		return fmt.Errorf("erreur écriture du message : %w", err)
	}
	if n != len(message) {
		_ = writer.Close()
		return fmt.Errorf("écriture incomplète du message")
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("erreur finalisation de l'envoi : %w", err)
	}
	return nil
}

func (client *SMTPClient) acquireConnection() (*smtp.Client, error) {
	if client == nil {
		return nil, fmt.Errorf("client SMTP absent")
	}

	for {
		client.mu.Lock()
		closed := client.closed
		done := client.done
		client.mu.Unlock()
		if closed {
			return nil, fmt.Errorf("pool SMTP fermé")
		}

		select {
		case <-done:
			return nil, fmt.Errorf("pool SMTP fermé")
		case connection := <-client.idle:
			if err := connection.Noop(); err == nil {
				return connection, nil
			}
			_ = connection.Close()
			client.releaseSlot()
			continue
		default:
		}

		select {
		case <-done:
			return nil, fmt.Errorf("pool SMTP fermé")
		case connection := <-client.idle:
			if err := connection.Noop(); err == nil {
				return connection, nil
			}
			_ = connection.Close()
			client.releaseSlot()
		case client.slots <- struct{}{}:
			cfg := client.Configuration
			if cfg == nil {
				client.releaseSlot()
				return nil, fmt.Errorf("configuration SMTP absente")
			}
			connection, err := dialSMTP(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPTLS)
			if err != nil {
				client.releaseSlot()
				return nil, err
			}
			if err := authenticateSMTP(connection, cfg, strings.TrimSpace(cfg.SMTPHost)); err != nil {
				_ = connection.Close()
				client.releaseSlot()
				return nil, err
			}
			return connection, nil
		}
	}
}

func (client *SMTPClient) releaseConnection(connection *smtp.Client) {
	if connection == nil {
		return
	}

	client.mu.Lock()
	closed := client.closed
	client.mu.Unlock()
	if closed {
		_ = connection.Close()
		client.releaseSlot()
		return
	}

	if err := connection.Reset(); err != nil {
		_ = connection.Close()
		client.releaseSlot()
		return
	}

	select {
	case client.idle <- connection:
	case <-client.done:
		_ = connection.Close()
		client.releaseSlot()
	default:
		_ = connection.Close()
		client.releaseSlot()
	}
}

func (client *SMTPClient) discardConnection(connection *smtp.Client) {
	if connection != nil {
		_ = connection.Close()
		client.releaseSlot()
	}
}

func (client *SMTPClient) releaseSlot() {
	select {
	case <-client.slots:
	default:
	}
}

func (client *SMTPClient) Close() {
	if client == nil {
		return
	}

	client.mu.Lock()
	if client.closed {
		client.mu.Unlock()
		return
	}
	client.closed = true
	close(client.done)
	client.mu.Unlock()

	for {
		select {
		case connection := <-client.idle:
			_ = connection.Quit()
			_ = connection.Close()
		default:
			return
		}
	}
}

func parseRecipients(kind string, addresses []string) ([]*mail.Address, error) {
	if kind == "destinataire" && len(addresses) == 0 {
		return nil, fmt.Errorf("au moins un destinataire est requis")
	}

	recipients := make([]*mail.Address, 0, len(addresses))
	for _, rawAddress := range addresses {
		address, err := mail.ParseAddress(strings.TrimSpace(rawAddress))
		if err != nil {
			return nil, fmt.Errorf("adresse %s invalide : %w", kind, err)
		}
		if strings.ContainsAny(address.Address, "\r\n") {
			return nil, fmt.Errorf("adresse %s invalide", kind)
		}
		recipients = append(recipients, address)
	}
	return recipients, nil
}

func dialSMTP(host string, port int, startTLS bool) (*smtp.Client, error) {
	address := net.JoinHostPort(host, fmt.Sprint(port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	networkConnection, err := dialer.Dial("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("connexion SMTP impossible : %w", err)
	}
	if err := networkConnection.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		_ = networkConnection.Close()
		return nil, fmt.Errorf("impossible de définir le délai réseau : %w", err)
	}

	tlsConfig := &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	}

	connectionCandidate := networkConnection
	if port == 465 {
		tlsConnection := tls.Client(networkConnection, tlsConfig)
		if err := tlsConnection.Handshake(); err != nil {
			_ = networkConnection.Close()
			return nil, fmt.Errorf("connexion TLS SMTP impossible : %w", err)
		}
		connectionCandidate = tlsConnection
	}

	connection, err := smtp.NewClient(connectionCandidate, host)
	if err != nil {
		_ = connectionCandidate.Close()
		return nil, fmt.Errorf("initialisation SMTP impossible : %w", err)
	}

	if port != 465 && startTLS {
		supported, _ := connection.Extension("STARTTLS")
		if !supported {
			_ = connection.Close()
			return nil, fmt.Errorf("STARTTLS non supporté par le serveur SMTP")
		}
		if err := connection.StartTLS(tlsConfig); err != nil {
			_ = connection.Close()
			return nil, fmt.Errorf("échec de l'activation de TLS : %w", err)
		}
	}

	return connection, nil
}

func authenticateSMTP(connection *smtp.Client, cfg *setting.Config, host string) error {
	user := strings.TrimSpace(cfg.SMTPUser)
	if user == "" && cfg.SMTPPassword == "" {
		return nil
	}
	if user == "" || cfg.SMTPPassword == "" {
		return fmt.Errorf("identifiants SMTP incomplets")
	}

	auth := smtp.PlainAuth("", user, cfg.SMTPPassword, host)
	if err := connection.Auth(auth); err != nil {
		return fmt.Errorf("erreur authentification SMTP : %w", err)
	}
	return nil
}
