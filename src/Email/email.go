package email

import (
	"archive/zip"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	setting "email-send-API/src/Setting"
	"email-send-API/src/database"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// constantes pour les statuts des emails et des pièces jointes
const (
	emailSending = "SENDING" // Statut de l'email en cours d'envoi
	emailSent    = "SENT"    // Statut de l'email envoyé avec succès
	emailFailed  = "FAILED"  // Statut de l'email ayant échoué à l'envoi

	uploadDir      = "storage/uploads" // Répertoire pour stocker les fichiers téléchargés
	maxFileSize    = 10 * 1024 * 1024  // 10 Mo
	maxTotalSize   = 25 * 1024 * 1024  // 25 Mo
	maxFiles       = 5                 // Nombre maximum de fichiers autorisés
	maxRequestSize = 27 * 1024 * 1024  // 27 Mo pour inclure les métadonnées de la requête
)

// AddEmailHandler crée un email avec ses pièces jointes et lance son envoi.
func AddEmailHandler(db *gorm.DB, smtpClient *SMTPClient) gin.HandlerFunc {
	return func(c *gin.Context) {

		// Limiter la taille de la requête.
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestSize)

		// Récupérer les informations de l'email.
		var dto database.CreateEmailDTO

		// Bind les données de la requête au DTO.
		if err := c.ShouldBind(&dto); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Données invalides.",
				"error":   err.Error(),
			})
			return
		}

		if dto.TypeContenu == "" {
			dto.TypeContenu = "HTML" // Valeur par défaut si non spécifiée
		}

		// Récupérer les fichiers de la requête.
		files, form, err := emailRequestFiles(c)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Impossible de récupérer les fichiers.",
			})
			return
		}
		if form != nil {
			defer form.RemoveAll() // Nettoyer les fichiers temporaires après la fin de la requête
		}

		// Vérifier le nombre de fichiers.
		if len(files) > maxFiles {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Maximum 5 fichiers autorisés.",
			})
			return
		}

		// Vérifier les tailles individuelles et cumulées.
		var totalSize int64
		mimeTypes := make([]string, len(files))

		// Parcourir les fichiers pour vérifier les tailles et les noms.
		for i, file := range files {
			filename := filepath.Base(strings.ReplaceAll(file.Filename, "\\", "/"))
			if filename == "." || filename == "" || utf8.RuneCountInString(filename) > 255 {
				c.JSON(http.StatusBadRequest, gin.H{
					"success": false,
					"message": "Nom de fichier invalide (255 caractères maximum).",
				})
				return
			}

			// Vérifier l'extension du fichier.
			ext := strings.ToLower(filepath.Ext(filename))
			if ext == "" {
				c.JSON(http.StatusBadRequest, gin.H{
					"success": false,
					"message": "Le fichier doit posséder une extension.",
				})
				return
			}
			// Vérifier si le fichier est vide ou invalide.
			if file.Size <= 0 {
				c.JSON(http.StatusBadRequest, gin.H{
					"success": false,
					"message": "Un fichier est vide ou invalide.",
				})
				return
			}

			// Vérifier la taille maximale d'un fichier.
			if file.Size > maxFileSize {
				c.JSON(http.StatusBadRequest, gin.H{
					"success": false,
					"message": "Un fichier dépasse la limite de 10 Mo.",
				})
				return
			}

			mimeType, err := attachmentMIMEType(file, filename)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{
					"success": false,
					"message": err.Error(),
				})
				return
			}
			mimeTypes[i] = mimeType

			totalSize += file.Size // Vérifier la taille totale des fichiers.
		}

		// Vérifier la taille totale des fichiers.
		if totalSize > maxTotalSize {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "La taille totale dépasse 25 Mo.",
			})
			return
		}

		applicationID, ok := setting.AuthenticatedApplicationID(c)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de l'authentification.",
			})
			return
		}

		// Préparer l'email.
		now := time.Now().UTC()

		// Créer l'enregistrement de l'email dans la base de données.
		emailRecord := database.Email{
			IDApplication:       applicationID,
			Destinataire:        pq.StringArray(dto.Destinataire),
			Objet:               dto.Objet,
			Message:             dto.Message,
			TypeContenu:         dto.TypeContenu,
			Statut:              emailSending,
			NombreMaxTentatives: 2,
			DelaiRetrySecondes:  5,
			DateCreation:        now,
			DateDebutTraitement: &now,
		}

		// Préparer les pièces jointes et enregistrer l'email et les pièces jointes dans la base de données.
		var attachments []database.PieceJointe
		var savedPaths []string

		// Nettoyer les fichiers en cas d'échec.
		cleanup := func() {
			for _, path := range savedPaths {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					log.Printf("Erreur suppression fichier %s: %v", path, err)
				}
			}
		}

		// Enregistrer l'email et les pièces jointes.
		err = db.Transaction(func(tx *gorm.DB) error {

			if err := tx.Create(&emailRecord).Error; err != nil {

				return err
			}

			// Enregistrer les pièces jointes.
			for i, file := range files { // Parcourir les fichiers téléchargés
				attachment, err := saveAttachment(file, emailRecord.IDEmail, mimeTypes[i])
				if err != nil {
					return err
				}

				// Enregistrer le chemin du fichier pour le nettoyage en cas d'échec.
				savedPaths = append(savedPaths, attachment.CheminFichier)
				attachments = append(attachments, attachment)
			}

			// Enregistrer les pièces jointes dans la base de données si elles existent.
			if len(attachments) > 0 {
				if err := tx.Create(&attachments).Error; err != nil {
					return err
				}
			}

			return nil
		})

		if err != nil {
			cleanup() // Nettoyer les fichiers en cas d'échec

			log.Printf("Erreur enregistrement email: %v", err)

			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de l'enregistrement de l'email et des pièces jointes.",
			})
			return
		}

		// Envoyer l'email.
		sendErr, attemptErr := sendWithAttempts(db, &emailRecord, smtpClient, dto.Cc, dto.Bcc, attachments)

		// Si une erreur s'est produite lors de l'enregistrement d'une tentative, elle est prioritaire sur l'erreur d'envoi.
		if attemptErr != nil {
			sendErr = attemptErr
		}

		// Enregistrer le résultat de l'envoi.
		finishedAt := time.Now().UTC()

		// Préparer les mises à jour pour l'email après l'envoi.
		updates := map[string]interface{}{
			"date_fin_traitement":      finishedAt,
			"date_prochaine_tentative": nil,
		}

		// Mettre à jour le statut et le message d'erreur en fonction du résultat de l'envoi.
		if sendErr != nil {
			message := sendErr.Error()
			updates["statut"] = emailFailed
			updates["message_erreur"] = message
		} else {
			updates["statut"] = emailSent
			updates["message_erreur"] = nil
		}

		// Mettre à jour l'email dans la base de données avec le résultat de l'envoi.
		if err := db.Model(&emailRecord).Updates(updates).Error; err != nil {
			log.Printf("Erreur mise à jour email: %v", err)

			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "L'envoi a été tenté, mais le résultat n'a pas pu être enregistré.",
			})
			return
		}

		// Mettre à jour l'objet emailRecord avec les nouvelles valeurs
		emailRecord.DateFinTraitement = &finishedAt
		emailRecord.DateProchaineTentative = nil

		if sendErr != nil {
			message := sendErr.Error()
			emailRecord.Statut = emailFailed
			emailRecord.MessageErreur = &message

			// Retourner une réponse d'erreur si l'envoi a échoué.
			if attemptErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{
					"success": false,
					"message": "Erreur lors de l'enregistrement d'une tentative.",
					"data":    emailRecord,
				})
				return
			}

			// Retourner une réponse d'erreur si l'envoi a échoué.
			c.JSON(http.StatusBadGateway, gin.H{
				"success": false,
				"message": "L'envoi de l'email a échoué.",
				"data": gin.H{
					"email":          emailRecord,
					"pieces_jointes": pieceJointeResponses(attachments),
				},
			})
			return
		}

		// Mettre à jour le statut de l'email en "SENT" et supprimer le message d'erreur
		emailRecord.Statut = emailSent
		emailRecord.MessageErreur = nil

		c.JSON(http.StatusCreated, gin.H{
			"success": true,
			"message": "Email envoyé avec succès.",
			"data": gin.H{
				"email":          emailRecord,
				"pieces_jointes": pieceJointeResponses(attachments),
			},
		})
	}
}

// emailRequestFiles  récupère les fichiers d'une requête multipart/form-data.
func emailRequestFiles(c *gin.Context) ([]*multipart.FileHeader, *multipart.Form, error) {
	if c.ContentType() != "multipart/form-data" {
		return nil, nil, nil
	}

	// Récupérer le formulaire multipart.
	form, err := c.MultipartForm()
	if err != nil {
		return nil, nil, err
	}

	// Trier les noms de champs pour un ordre cohérent.
	fieldNames := make([]string, 0, len(form.File))
	for fieldName := range form.File {
		fieldNames = append(fieldNames, fieldName)
	}
	sort.Strings(fieldNames) // Tri pour un ordre cohérent

	// Récupérer tous les fichiers pour chaque nom de champ.
	var files []*multipart.FileHeader
	for _, fieldName := range fieldNames {
		files = append(files, form.File[fieldName]...)
	}
	return files, form, nil
}

// attachmentMIMEType valide l'extension et le contenu du fichier avant son stockage.
func attachmentMIMEType(file *multipart.FileHeader, filename string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	src, err := file.Open()
	if err != nil {
		return "", fmt.Errorf("impossible de lire le fichier %q", filename)
	}
	defer src.Close() // Assurer la fermeture du fichier après la lecture

	// Vérifier le type  en fonction de l'extension et du contenu du fichier.
	buffer := make([]byte, 512)
	n, readErr := io.ReadFull(src, buffer)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return "", fmt.Errorf("impossible de lire le fichier %q", filename)
	}
	// Détecter le type  du fichier en fonction de son contenu.
	detectedType := http.DetectContentType(buffer[:n])

	switch ext {
	case ".pdf":
		if detectedType == "application/pdf" {
			return "application/pdf", nil
		}
	case ".gif":
		if detectedType == "image/gif" {
			return "image/gif", nil
		}
	case ".png":
		if detectedType == "image/png" {
			return "image/png", nil
		}
	case ".jpg", ".jpeg":
		if detectedType == "image/jpeg" {
			return "image/jpeg", nil
		}
	case ".xls":
		if n >= 8 && string(buffer[:8]) == "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1" {
			return "application/vnd.ms-excel", nil
		} // Vérifier si le fichier est un fichier Excel (XLSX)
	case ".xlsx":
		archive, err := zip.NewReader(src, file.Size)
		if err == nil {
			hasContentTypes := false
			hasWorkbook := false
			for _, entry := range archive.File {
				switch entry.Name {
				case "[Content_Types].xml":
					hasContentTypes = true
				case "xl/workbook.xml":
					hasWorkbook = true
				}
			}
			// Vérifier si le fichier est un fichier Excel (XLSX) valide
			if hasContentTypes && hasWorkbook {
				return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", nil
			}
		}

	case ".doc":
		// Vérifier la signature binaire des anciens fichiers Word
		if n >= 8 && string(buffer[:8]) == "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1" {
			return "application/msword", nil
		}

		// Vérifier si le fichier est un fichier Word (DOCX)
	case ".docx":
		archive, err := zip.NewReader(src, file.Size)
		if err == nil {
			hasContentTypes := false
			hasDocument := false

			// Parcourir les fichiers dans l'archive ZIP pour vérifier la présence des fichiers nécessaires
			for _, entry := range archive.File {
				switch entry.Name {
				case "[Content_Types].xml":
					hasContentTypes = true
				case "word/document.xml":
					hasDocument = true
				}
			}

			// Vérifier si le fichier est un fichier Word (DOCX) valide
			if hasContentTypes && hasDocument {
				return "application/vnd.openxmlformats-officedocument.wordprocessingml.document", nil
			}
		}

	}

	return "", fmt.Errorf("type de fichier non autorisé ou contenu invalide : %s", filename)
}

// pieceJointeResponses convertit les pièces jointes en DTO pour la réponse JSON.
func pieceJointeResponses(attachments []database.PieceJointe) []database.PieceJointeResponseDTO {
	responses := make([]database.PieceJointeResponseDTO, 0, len(attachments))
	for _, attachment := range attachments {
		responses = append(responses, database.PieceJointeResponseDTO{
			IDPieceJointe: attachment.IDPieceJointe,
			NomFichier:    attachment.NomFichier,
			TypeMIME:      attachment.TypeMIME,
			TailleFichier: attachment.TailleFichier,
		})
	}
	return responses
}

// saveAttachment enregistre un fichier et prépare ses informations.
func saveAttachment(file *multipart.FileHeader, emailID int64, mimeType string) (database.PieceJointe, error) {

	var attachment database.PieceJointe

	src, err := file.Open() // Ouvrir le fichier téléchargé pour lecture
	if err != nil {
		return attachment, fmt.Errorf("ouverture du fichier %q impossible : %w", file.Filename, err)
	}
	defer src.Close()

	// Générer un nom unique.yyy
	randomBytes := make([]byte, 16)

	if _, err := rand.Read(randomBytes); err != nil {
		return attachment, err
	}

	// Générer un nom unique.
	originalName := filepath.Base(strings.ReplaceAll(file.Filename, "\\", "/"))
	if originalName == "." || originalName == "" || utf8.RuneCountInString(originalName) > 255 {
		return attachment, fmt.Errorf("nom de fichier invalide (255 caractères maximum)")
	}
	// Générer un nom de fichier unique pour éviter les collisions.
	filename := hex.EncodeToString(randomBytes) +
		strings.ToLower(filepath.Ext(originalName))

	destination := filepath.Join(uploadDir, filename) // Chemin complet du fichier à enregistrer

	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		return attachment, err
	}

	// Enregistrer physiquement le fichier.
	dst, err := os.OpenFile(
		destination,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0600,
	)
	if err != nil {
		return attachment, err
	}
	// Copier le contenu du fichier téléchargé vers le fichier de destination.
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()

	if copyErr != nil {
		_ = os.Remove(destination)
		return attachment, copyErr
	}

	// Vérifier si la fermeture du fichier a échoué et supprimer le fichier si nécessaire
	if closeErr != nil {
		_ = os.Remove(destination)
		return attachment, closeErr
	}

	// Préparer l'enregistrement de la pièce jointe dans la base de données.
	attachment = database.PieceJointe{
		IDEmail:       emailID,
		NomFichier:    originalName,
		TypeMIME:      mimeType,
		CheminFichier: destination,
		TailleFichier: file.Size,
		DateCreation:  time.Now().UTC(),
	}

	return attachment, nil
}

// ListEmailsHandler retourne les emails de l'application authentifiée.
func ListEmailsHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		applicationID, ok := setting.AuthenticatedApplicationID(c)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de l'authentification.",
			})
			return
		}
		// Récupérer les emails pour l'application authentifiée.
		emails := make([]database.Email, 0)

		if err := db.Where("id_application = ?", applicationID).
			Order("id_email DESC").Find(&emails).Error; err != nil {

			log.Printf("Erreur consultation emails: %v", err)

			// Retourner une réponse d'erreur si la récupération des emails a échoué.
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de la consultation des emails.",
			})
			return
		}

		// Retourner les emails dans la réponse JSON.
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data":    emails,
		})
	}
}

// ListEmailAttemptsHandler retourne les tentatives des emails de l'application authentifiée.
func ListEmailAttemptsHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		applicationID, ok := setting.AuthenticatedApplicationID(c)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de l'authentification.",
			})
			return
		}

		// Récupérer les tentatives d'envoi pour l'application authentifiée.
		attempts := make([]database.Envoie, 0)
		if err := db.Model(&database.Envoie{}).
			Where(
				"EXISTS ("+
					"SELECT 1 FROM emails "+
					"WHERE emails.id_email = tentatives_envoi.id_email "+
					"AND emails.id_application = ?)",
				applicationID,
			).
			// Sélectionner les colonnes nécessaires pour la réponse.
			Order("tentatives_envoi.id_email ASC").
			Order("tentatives_envoi.numero_tentative ASC").
			Find(&attempts).Error; err != nil {
			log.Printf("Erreur consultation tentatives application %d: %v", applicationID, err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de la consultation des tentatives d'envoi.",
			})
			return
		}

		// Convertir les tentatives en DTO pour la réponse JSON.
		responses := make([]database.ResponseEnvoieDTO, 0, len(attempts))
		for _, attempt := range attempts {
			responses = append(responses, database.ResponseEnvoieDTO{
				IDTentative:     attempt.IDTentative,
				IDEmail:         attempt.IDEmail,
				NumeroTentative: attempt.NumeroTentative,
				DateTentative:   attempt.DateTentative,
				Statut:          attempt.Statut,
				MessageErreur:   attempt.MessageErreur,
				ReponseServeur:  attempt.ReponseServeur,
			})
		}
		// Retourner les tentatives dans la réponse JSON.
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data":    responses,
		})
	}
}
