package email

import (
	"fmt"
	"time"

	"email-send-API/src/database"

	"gorm.io/gorm"
)

const (
	attemptRunning = "EN_COURS"
	attemptSuccess = "REUSSIE"
	attemptFailure = "ECHEC"
)

// sendWithAttempts effectue une seule tentative d'envoi  et conserve son résultat dans la base de données.
func sendWithAttempts(
	db *gorm.DB,
	emailRecord *database.Email,
	smtpClient *SMTPClient,
	attachments []database.PieceJointe,
) (error, error) {

	if db == nil {
		return nil, fmt.Errorf("base de données absente")
	}

	if emailRecord == nil {
		return nil, fmt.Errorf("email absent")
	}

	if smtpClient == nil {
		return nil, fmt.Errorf("client SMTP absent")
	}

	if emailRecord.NombreMaxTentatives < 1 {
		return nil, fmt.Errorf("le nombre maximum de tentatives doit être supérieur à zéro")
	}

	// Récupérer le numéro de la prochaine tentative.
	var nombreTentatives int64

	if err := db.Model(&database.Envoie{}).
		Where("id_email = ?", emailRecord.IDEmail).
		Count(&nombreTentatives).Error; err != nil {

		return nil, fmt.Errorf(
			"impossible de compter les tentatives : %w",
			err,
		)
	}

	if nombreTentatives >= int64(emailRecord.NombreMaxTentatives) {
		return nil, fmt.Errorf("nombre maximum de tentatives atteint")
	}

	numero := int(nombreTentatives) + 1

	// Créer l'enregistrement de tentative.
	attempt := database.Envoie{
		IDEmail:         emailRecord.IDEmail,
		NumeroTentative: numero,
		DateTentative:   time.Now().UTC(),
		Statut:          attemptRunning,
	}

	if err := db.Create(&attempt).Error; err != nil {
		return nil, fmt.Errorf(
			"impossible de créer la tentative %d : %w",
			numero,
			err,
		)
	}

	// Effectuer une seule tentative SMTP.
	sendErr := smtpClient.SendEmail(
		emailRecord.Destinataire,
		emailRecord.Cc,
		emailRecord.Bcc,
		emailRecord.Objet,
		emailRecord.Message,
		emailRecord.TypeContenu,
		attachments,
	)

	// Préparer le résultat de la tentative.
	updates := map[string]interface{}{}

	if sendErr != nil {
		updates["statut"] = attemptFailure
		updates["message_erreur"] = sendErr.Error()
	} else {
		updates["statut"] = attemptSuccess
		updates["message_erreur"] = nil
	}

	// Enregistrer le résultat.
	if err := db.Model(&attempt).Updates(updates).Error; err != nil {
		return sendErr, fmt.Errorf(
			"impossible d'enregistrer le résultat de la tentative %d : %w",
			numero,
			err,
		)
	}

	return sendErr, nil

}
