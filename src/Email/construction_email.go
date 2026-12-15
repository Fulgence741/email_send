package email

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"

	"email-send-API/src/database"
)

// Structure pour gérer l'écriture de données
type mimeLineWriter struct {
	writer io.Writer // Destination
	column int       // Compte le nombre de caractères écrits sur la ligne
}

// Fonction pour contrôler la longueur des lignes pendant l'écriture
func (request *mimeLineWriter) Write(data []byte) (int, error) {
	if request == nil || request.writer == nil {
		return 0, fmt.Errorf("écrivain MIME absent")
	}

	total := 0 // Permet de compter le nombre d'octets écrits

	for len(data) > 0 {

		// Déterminer le nombre de caractères restants avant d'atteindre 76
		size := 76 - request.column

		if size > len(data) {
			size = len(data)
		}

		n, err := request.writer.Write(data[:size])
		total += n
		request.column += n
		data = data[n:]

		if err != nil {
			return total, err
		}

		if n != size {
			return total, io.ErrShortWrite
		}

		// Retourner à la ligne si l'on atteint 76 caractères
		if request.column == 76 {

			// Gère le retour à la ligne
			n, err := io.WriteString(request.writer, "\r\n")
			if err != nil {
				return total, err
			}

			if n != 2 {
				return total, io.ErrShortWrite
			}

			// Réinitialisation du compteur sur une nouvelle ligne
			request.column = 0
		}
	}

	return total, nil
}

// Fonction pour construire un email
func buildMIMEMessage(from *mail.Address,
	destinataires []*mail.Address,
	cc []*mail.Address,
	subject,
	body,
	contentType string,
	attachments []database.PieceJointe) ([]byte, error) {
	if from == nil || len(destinataires) == 0 {
		return nil, fmt.Errorf("expéditeur ou destinataire absent")
	}

	if strings.ContainsAny(subject, "\r\n") {
		return nil, fmt.Errorf("objet email invalide")
	}

	if strings.ContainsAny(from.String(), "\r\n") {
		return nil, fmt.Errorf("adresse email invalide")
	}

	var bodyType string

	switch strings.ToUpper(strings.TrimSpace(contentType)) {
	case "TEXT":
		bodyType = "text/plain"
	case "HTML":
		bodyType = "text/html"
	default:
		return nil, fmt.Errorf("type de contenu invalide : TEXT ou HTML attendu")
	}

	// Stockage progressif des données
	var message bytes.Buffer

	fmt.Fprintf(&message, "From: %s\r\n", from.String()) // Ajout de l'expéditeur
	toAddresses := make([]string, len(destinataires))    // Préparer les adresses des destinataires pour l'en-tête "To"

	// Construire l'en-tête "To" avec les adresses des destinataires
	for i, recipient := range destinataires {
		toAddresses[i] = recipient.String()
	}

	// Ajouter l'en-tête "To" avec les adresses des destinataires
	fmt.Fprintf(&message, "To: %s\r\n", strings.Join(toAddresses, ", "))
	if len(cc) > 0 {
		// Ajouter l'en-tête "Cc" si des destinataires en copie sont présents
		ccAddresses := make([]string, len(cc))
		for i, recipient := range cc {
			ccAddresses[i] = recipient.String()
		}
		fmt.Fprintf(&message, "Cc: %s\r\n", strings.Join(ccAddresses, ", "))
	}
	// Ajouter l'en-tête "Subject" avec l'objet de l'email
	fmt.Fprintf(&message, "Subject: %s\r\n", mime.QEncoding.Encode("UTF-8", subject)) // Ajout de l'objet

	message.WriteString("MIME-Version: 1.0\r\n") // La version utilisée

	// Vérifier si le message contient des pièces jointes
	if len(attachments) == 0 {
		fmt.Fprintf(&message, "Content-Type: %s; charset=UTF-8\r\n", bodyType)
		message.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")

		writer := quotedprintable.NewWriter(&message)

		// Écrire le corps du message
		if _, err := io.WriteString(writer, body); err != nil {
			_ = writer.Close()
			return nil, fmt.Errorf("écriture du corps impossible : %w", err)
		}

		// Fermer l'écrivain du message
		if err := writer.Close(); err != nil {
			return nil, fmt.Errorf("fermeture du corps impossible : %w", err)
		}

		// Récupérer le contenu sous forme de tableau d'octets
		return message.Bytes(), nil
	}

	// Construire un email contenant une ou plusieurs pièces jointes
	multipartWriter := multipart.NewWriter(&message)

	fmt.Fprintf(
		&message,
		"Content-Type: %s\r\n\r\n",
		mime.FormatMediaType("multipart/mixed", map[string]string{
			"boundary": multipartWriter.Boundary(),
		}),
	)

	// Ajouter le corps du message en tant que première partie
	bodyHeader := make(textproto.MIMEHeader)
	bodyHeader.Set("Content-Type", bodyType+"; charset=UTF-8")
	bodyHeader.Set("Content-Transfer-Encoding", "quoted-printable")

	bodyPart, err := multipartWriter.CreatePart(bodyHeader)
	if err != nil {
		return nil, fmt.Errorf("création du corps MIME impossible : %w", err)
	}

	// Écrire le corps du message en utilisant l'encodage quoted-printable
	bodyWriter := quotedprintable.NewWriter(bodyPart)

	if _, err := io.WriteString(bodyWriter, body); err != nil {
		_ = bodyWriter.Close()
		return nil, fmt.Errorf("écriture du corps impossible : %w", err)
	}

	if err := bodyWriter.Close(); err != nil {
		return nil, fmt.Errorf("fermeture du corps impossible : %w", err)
	}

	// Parcourir toutes les pièces jointes en ignorant l'index
	for _, attachment := range attachments {

		// Ajouter chaque pièce jointe au message
		if err := writeAttachment(multipartWriter, attachment); err != nil {
			return nil, err
		}
	}

	// Fermeture de multipart
	if err := multipartWriter.Close(); err != nil {
		return nil, fmt.Errorf("fermeture multipart impossible : %w", err)
	}

	return message.Bytes(), nil
}

// Intégration d'une pièce jointe dans l'email
func writeAttachment(writer *multipart.Writer, attachment database.PieceJointe) error {
	if writer == nil {
		return fmt.Errorf("écrivain multipart absent")
	}

	if strings.TrimSpace(attachment.CheminFichier) == "" {
		return fmt.Errorf("chemin de pièce jointe absent")
	}

	// Récupérer le nom de fichier de la pièce jointe
	filename := filepath.Base(strings.ReplaceAll(attachment.NomFichier, "\\", "/"))

	// Vérifier si le nom de fichier est valide
	if filename == "." || // Le nom de fichier ne doit pas être un point (.) ou deux points (..)
		filename == "/" || // Le nom de fichier ne doit pas être un slash (/)
		filename == "" || // Le nom de fichier ne doit pas être vide
		strings.ContainsAny(filename, "\r\n\x00") {
		return fmt.Errorf("nom de pièce jointe invalide")
	}

	// Déterminer le type MIME de la pièce jointe
	contentType, params, err := mime.ParseMediaType(attachment.TypeMIME)

	// Vérifier si le type MIME est valide
	if err != nil {
		return fmt.Errorf("type MIME invalide : %w", err)
	}

	// Liste des types MIME autorisés pour les pièces jointes
	allowedTypes := map[string]bool{
		"application/pdf":          true, // Autoriser les fichiers PDF
		"image/gif":                true, // Autoriser les fichiers GIF
		"image/png":                true, // Autoriser les fichiers PNG
		"image/jpeg":               true, // Autoriser les fichiers JPEG
		"application/vnd.ms-excel": true, // Autoriser les fichiers Excel (XLS)
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": true, // Autoriser les fichiers Excel (XLSX)
		"application/msword": true, // Autoriser les fichiers Word
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true, // Autoriser les fichiers Word (DOCX)
	}

	// Vérifier si le type MIME est autorisé
	contentType = strings.ToLower(contentType)

	if !allowedTypes[contentType] {
		return fmt.Errorf("type de fichier non autorisé : %s", contentType)
	}

	// Ouverture du fichier de la pièce jointe pour lecture
	file, err := os.Open(attachment.CheminFichier)
	if err != nil {
		return fmt.Errorf(
			"ouverture de la pièce jointe %q impossible : %w",
			filename,
			err,
		)
	}
	defer file.Close()

	// Formatage du type MIME et de la disposition de la pièce jointe
	contentType = mime.FormatMediaType(contentType, params) // Formatage du type MIME avec les paramètres

	disposition := mime.FormatMediaType("attachment", map[string]string{
		"filename": filename,
	}) // Formatage de la disposition de la pièce jointe avec le nom de fichier

	if disposition == "" {
		return fmt.Errorf("nom de pièce jointe invalide")
	}

	// Création d'une nouvelle partie pour la pièce jointe avec les en-têtes appropriés
	header := make(textproto.MIMEHeader)
	header.Set("Content-Type", contentType)
	header.Set("Content-Disposition", disposition)
	header.Set("Content-Transfer-Encoding", "base64")

	part, err := writer.CreatePart(header)
	if err != nil {
		return fmt.Errorf("création de la pièce jointe impossible : %w", err)
	}

	// Encodage du contenu de la pièce jointe en base64 et écriture dans la partie correspondante
	lineWriter := &mimeLineWriter{
		writer: part,
	}

	encoder := base64.NewEncoder(base64.StdEncoding, lineWriter)

	_, copyErr := io.Copy(encoder, file)
	encoderErr := encoder.Close()

	// Gestion des erreurs lors de la lecture et de l'encodage de la pièce jointe
	if copyErr != nil {
		return fmt.Errorf(
			"lecture de la pièce jointe %q impossible : %w",
			filename,
			copyErr,
		)
	}

	// Fermeture de l'encodeur et du fichier, gestion des erreurs
	if encoderErr != nil {
		return fmt.Errorf(
			"encodage de la pièce jointe %q impossible : %w",
			filename,
			encoderErr,
		)
	}

	// Fermeture du fichier et gestion des erreurs
	if err := file.Close(); err != nil {
		return fmt.Errorf(
			"fermeture de la pièce jointe %q impossible : %w",
			filename,
			err,
		)
	}

	return nil
}
