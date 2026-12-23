package email

import (
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	setting "email-send-API/src/Setting"
	"email-send-API/src/database"
)

type SMTPClient struct {
	Configuration *setting.Config
}

// NewSMTPClient crée un nouveau client SMTP avec la configuration fournie.
func NewSMTPClient(cfg *setting.Config) *SMTPClient {
	return &SMTPClient{
		Configuration: cfg,
	}
}

// SendEmail envoie un email en utilisant la configuration SMTP du client.
func (client *SMTPClient) SendEmail(
	destinataire []string,
	cc []string,
	bcc []string,
	subject,
	body,
	contentType string,
	attachments []database.PieceJointe) error {

	// Vérifier la configuration
	if client == nil || client.Configuration == nil {
		return fmt.Errorf("configuration SMTP absente")
	}

	cfg := client.Configuration

	host := strings.TrimSpace(cfg.SMTPHost)

	// Vérifier le serveur SMTP
	if host == "" {
		return fmt.Errorf("SMTP_HOST est requis")
	}

	// Vérifier le port SMTP
	if cfg.SMTPPort < 1 || cfg.SMTPPort > 65535 {
		return fmt.Errorf("SMTP_PORT invalide")
	}

	// Vérifier les identifiants SMTP
	/* if strings.TrimSpace(cfg.SMTPUser) == "" || cfg.SMTPPassword == "" {
		return fmt.Errorf("identifiants SMTP manquants")
	} */

	if cfg.AppEnv != "test" {
		if cfg.SMTPUser == "" || cfg.SMTPPassword == "" {
			return fmt.Errorf("identifiants SMTP manquants")
		}
	}

	// Vérifier l'adresse expéditeur
	from, err := mail.ParseAddress(cfg.SMTPFrom)
	if err != nil {
		return fmt.Errorf("adresse expéditeur invalide : %w", err)
	}
	// vérifier les addresses destinataires
	if len(destinataire) == 0 {
		return fmt.Errorf("au moins un destinataire est requis")
	}
	recipients := make([]*mail.Address, 0, len(destinataire))
	for _, address := range destinataire {
		recipient, err := mail.ParseAddress(address)
		if err != nil {
			return fmt.Errorf("adresse destinataire invalide : %w", err)
		}
		recipients = append(recipients, recipient)
	}
	ccRecipients := make([]*mail.Address, 0, len(cc))
	for _, address := range cc {
		recipient, err := mail.ParseAddress(address)
		if err != nil {
			return fmt.Errorf("adresse en copie invalide : %w", err)
		}
		ccRecipients = append(ccRecipients, recipient)
	}

	// vérifier les addresses destinataires en copie cachée
	bccRecipients := make([]*mail.Address, 0, len(bcc))
	for _, address := range bcc {
		recipient, err := mail.ParseAddress(address)
		if err != nil {
			return fmt.Errorf("adresse en copie cachée invalide : %w", err)
		}
		// Ajouter les destinataires en copie cachée à la liste des destinataires pour l'envoi SMTP
		bccRecipients = append(bccRecipients, recipient)
	}

	// Vérifier l'objet de l'email contre les injections d'en-têtes
	if strings.ContainsAny(subject, "\r\n") {
		return fmt.Errorf("objet email invalide")
	}

	// Vérifier le type de contenu
	contentType = strings.ToUpper(strings.TrimSpace(contentType))

	if contentType != "TEXT" && contentType != "HTML" {
		return fmt.Errorf("type de contenu invalide : TEXT ou HTML attendu")
	}

	// Construire le message MIME
	message, err := buildMIMEMessage(from, recipients, ccRecipients, subject, body, contentType, attachments)
	if err != nil {
		return fmt.Errorf("construction du message impossible : %w", err)
	}
	// Construire l'adresse du serveur SMTP
	address := net.JoinHostPort(host, fmt.Sprint(cfg.SMTPPort))

	// Établir une connexion avec timeout
	dialer := net.Dialer{
		Timeout: 10 * time.Second,
	}

	connected, err := dialer.Dial("tcp", address)
	if err != nil {
		return fmt.Errorf("connexion SMTP impossible : %w", err)
	}

	defer connected.Close()

	if err := connected.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return fmt.Errorf("impossible de définir le délai réseau : %w", err)
	}
	// Créer le client SMTP
	smtpConnection, err := smtp.NewClient(connected, host)
	if err != nil {
		return fmt.Errorf("initialisation SMTP impossible : %w", err)
	}

	defer smtpConnection.Close()

	// Configurer TLS uniquement si activé
	if cfg.SMTPTLS {

		tlsConfig := &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		}

		// Vérifier si le serveur supporte STARTTLS
		ok, _ := smtpConnection.Extension("STARTTLS")

		if !ok {
			return fmt.Errorf("STARTTLS non supporté par le serveur SMTP")
		}

		// Activer STARTTLS
		if err := smtpConnection.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("échec de l'activation de TLS : %w", err)
		}
	}

	// Authentification SMTP
	var auth smtp.Auth

	if cfg.SMTPUser != "" && cfg.SMTPPassword != "" {
		auth = smtp.PlainAuth(
			"",
			cfg.SMTPUser,
			cfg.SMTPPassword,
			host,
		)
	}

	/* if err := smtpConnection.Auth(auth); err != nil {
		return fmt.Errorf("erreur authentification SMTP : %w", err)
	} */

	// Authentification SMTP uniquement si les identifiants sont renseignés
	if auth != nil {
		if err := smtpConnection.Auth(auth); err != nil {
			return fmt.Errorf("erreur authentification SMTP : %w", err)
		}
	}

	// Définir l'expéditeur
	if err := smtpConnection.Mail(from.Address); err != nil {
		return fmt.Errorf("erreur définition expéditeur : %w", err)
	}

	// Ajouter tous les destinataires à l'enveloppe SMTP, y compris les adresses en copie.
	allRecipients := append(append(recipients, ccRecipients...), bccRecipients...)
	for _, recipient := range allRecipients {
		if err := smtpConnection.Rcpt(recipient.Address); err != nil {
			return fmt.Errorf("erreur définition du destinataire %q : %w", recipient.Address, err)
		}
	}

	// Préparer l'envoi du message
	writer, err := smtpConnection.Data()
	if err != nil {
		return fmt.Errorf("impossible de préparer le message : %w", err)
	}

	// Écrire le contenu du message
	n, err := writer.Write(message)

	if err != nil {
		_ = writer.Close()
		return fmt.Errorf("erreur écriture du message : %w", err)
	}

	if n != len(message) {
		_ = writer.Close()
		return fmt.Errorf("écriture incomplète du message")
	}

	// Terminer l'envoi
	if err := writer.Close(); err != nil {
		return fmt.Errorf("erreur finalisation de l'envoi : %w", err)
	}

	// Fermer proprement la session SMTP
	if err := smtpConnection.Quit(); err != nil {
		log.Printf("email accepté par le serveur SMTP, mais fermeture de session impossible: %v", err)
	}

	return nil
}
