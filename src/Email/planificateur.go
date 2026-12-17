package email

import (
	"context"
	"email-send-API/src/database"
	"errors"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	statusEmailPending    = "PENDING"
	statusEmailProcessing = "PROCESSING"
	statusEmailSent       = "SENT"
	statusEmailRetry      = "RETRY"
	statusEmailFailed     = "FAILED"
)

// configurationPlanificateur contient les paramètres de configuration du planificateur d'envoi d'emails.
// PlanificateurConfig contient les paramètres publics du planificateur.
type PlanificateurConfig struct {
	Intervalle time.Duration
}

// Planificateur contient les dépendances nécessaires  au traitement automatique des emails.
type Planificateur struct {
	db         *gorm.DB
	smtpClient *SMTPClient
	config     PlanificateurConfig
}

// NewPlanificateur prépare le planificateur sans le démarrer.
func NewPlanificateur(
	db *gorm.DB,
	smtpClient *SMTPClient,
	config PlanificateurConfig) (*Planificateur, error) {

	if db == nil {
		return nil, fmt.Errorf("base de données absente")
	}

	if smtpClient == nil {
		return nil, fmt.Errorf("client SMTP absent")
	}

	if config.Intervalle <= 0 {
		return nil, fmt.Errorf(
			"l'intervalle du planificateur doit être supérieur à zéro",
		)
	}

	return &Planificateur{
		db:         db,
		smtpClient: smtpClient,
		config:     config,
	}, nil

}

// Demarrer lance le planificateur jusqu'à l'annulation du contexte.
func (p *Planificateur) Demarrer(ctx context.Context) error {

	if p == nil {
		return fmt.Errorf("planificateur absent")
	}

	if ctx == nil {
		return fmt.Errorf("contexte du planificateur absent")
	}

	// Créer un ticker qui déclenche un cycle à chaque intervalle.
	ticker := time.NewTicker(p.config.Intervalle)

	// Arrêter le ticker lorsque la fonction se termine.
	defer ticker.Stop()

	log.Println("Planificateur d'emails démarré.")

	for {

		select {

		// Arrêt du planificateur.
		case <-ctx.Done():
			log.Println("Arrêt du planificateur d'emails.")
			return nil

		// Déclenchement d'un nouveau cycle.
		case <-ticker.C:

			if ctx.Err() != nil {
				return nil
			}

			log.Println("Démarrage d'un cycle de traitement des emails.")

			if err := p.traiterEmails(ctx); err != nil {
				log.Printf(
					"Erreur pendant le cycle du planificateur : %v",
					err,
				)
			}
		}
	}

}

// traiterEmails traite séquentiellement tous les emails disponibles.
func (p *Planificateur) traiterEmails(ctx context.Context) error {

	for {

		// Vérifier si le planificateur doit s'arrêter.
		if err := ctx.Err(); err != nil {
			return nil
		}

		// Réserver un email disponible.
		emailRecord, err := p.reserverEmail(ctx)

		if err != nil {
			return err
		}

		// Aucun email disponible.
		if emailRecord == nil {
			log.Println("Aucun email en attente de traitement.")
			return nil
		}

		log.Printf(
			"Traitement de l'email numéro %d",
			emailRecord.IDEmail,
		)

		// Traiter l'email réservé.
		if err := p.traiterEmail(ctx, emailRecord); err != nil {

			log.Printf(
				"Erreur traitement email %d : %v",
				emailRecord.IDEmail,
				err,
			)
		}
	}

}

// reserverEmail sélectionne et réserve un email disponible.
func (p *Planificateur) reserverEmail(ctx context.Context) (*database.Email, error) {

	var emailRecord database.Email

	now := time.Now().UTC()

	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {

		// Sélectionner et verrouiller un email éligible.
		result := tx.
			Clauses(clause.Locking{
				Strength: "UPDATE",
				Options:  "SKIP LOCKED",
			}).
			Where(
				"(statut = ? OR (statut = ? AND date_prochaine_tentative <= ?))",
				statusEmailPending,
				statusEmailRetry,
				now,
			).
			Order("id_email ASC").
			First(&emailRecord)

		if result.Error != nil {
			return result.Error
		}

		// Réserver l'email en passant son statut à PROCESSING.
		update := tx.Model(&database.Email{}).
			Where(
				"id_email = ? AND (statut = ? OR (statut = ? AND date_prochaine_tentative <= ?))",
				emailRecord.IDEmail,
				statusEmailPending,
				statusEmailRetry,
				now,
			).
			Updates(map[string]interface{}{
				"statut":                   statusEmailProcessing,
				"date_debut_traitement":    now,
				"date_fin_traitement":      nil,
				"date_prochaine_tentative": nil,
			})

		if update.Error != nil {
			return update.Error
		}

		if update.RowsAffected != 1 {
			return fmt.Errorf(
				"impossible de réserver l'email %d",
				emailRecord.IDEmail,
			)
		}

		return nil
	})

	if err != nil {

		// Aucun email disponible.
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}

		return nil, fmt.Errorf(
			"erreur lors de la réservation d'un email : %w",
			err,
		)
	}

	// Actualiser les informations de notre structure Go.
	emailRecord.Statut = statusEmailProcessing
	emailRecord.DateDebutTraitement = &now
	emailRecord.DateFinTraitement = nil
	emailRecord.DateProchaineTentative = nil

	return &emailRecord, nil

}

// traiterEmail sera responsable de l'envoi SMTP et de l'enregistrement du résultat dans PostgreSQL.
func (p *Planificateur) traiterEmail(ctx context.Context, emailRecord *database.Email) error {
	// Charger les pièces jointes avant la tentative SMTP.
	attachments, err := p.chargerPiecesJointes(ctx, emailRecord.IDEmail)
	if err != nil {
		return err
	}

	// Effectuer une tentative SMTP et enregistrer son résultat.
	sendErr, err := sendWithAttempts(p.db.WithContext(ctx), emailRecord, p.smtpClient, attachments)
	if err != nil {
		// Une erreur technique de suivi ne doit pas écraser l'échec SMTP.
		if sendErr != nil {
			return fmt.Errorf("%v; erreur de suivi: %w", sendErr, err)
		}
		return err
	}

	now := time.Now().UTC()

	// Compter les tentatives réellement enregistrées pour décider du prochain état.
	var attempts int64
	if err := p.db.WithContext(ctx).
		Model(&database.Envoie{}).
		Where("id_email = ?", emailRecord.IDEmail).
		Count(&attempts).Error; err != nil {
		return fmt.Errorf("impossible de compter les tentatives de l'email %d: %w", emailRecord.IDEmail, err)
	}

	if sendErr == nil {
		// Le dernier cycle marquant l'email comme envoyé met fin aux retry.
		updates := map[string]interface{}{
			"statut":                   statusEmailSent,
			"date_fin_traitement":      now,
			"date_prochaine_tentative": nil,
			"message_erreur":           nil,
		}
		if err := p.db.WithContext(ctx).
			Model(&database.Email{}).
			Where("id_email = ? AND statut = ?", emailRecord.IDEmail, statusEmailProcessing).
			Updates(updates).Error; err != nil {
			return fmt.Errorf("impossible de confirmer l'envoi de l'email %d: %w", emailRecord.IDEmail, err)
		}
		log.Printf("Email %d envoyé avec succès.", emailRecord.IDEmail)
		return nil
	}

	// Une erreur définitive est enregistrée seulement après toutes les tentatives.
	if attempts >= int64(emailRecord.NombreMaxTentatives) {
		updates := map[string]interface{}{
			"statut":                   statusEmailFailed,
			"date_fin_traitement":      now,
			"date_prochaine_tentative": nil,
			"message_erreur":           sendErr.Error(),
		}
		if err := p.db.WithContext(ctx).
			Model(&database.Email{}).
			Where("id_email = ? AND statut = ?", emailRecord.IDEmail, statusEmailProcessing).
			Updates(updates).Error; err != nil {
			return fmt.Errorf("impossible d'enregistrer l'échec final de l'email %d: %w", emailRecord.IDEmail, err)
		}
		log.Printf("Email %d définitivement en échec : %v", emailRecord.IDEmail, sendErr)
		return nil
	}

	// Programmer la prochaine tentative avec le délai associé à l'email.
	nextAttempt := now.Add(time.Duration(emailRecord.DelaiRetrySecondes) * time.Second)
	updates := map[string]interface{}{
		"statut":                   statusEmailRetry,
		"date_fin_traitement":      nil,
		"date_prochaine_tentative": nextAttempt,
		"message_erreur":           sendErr.Error(),
	}
	if err := p.db.WithContext(ctx).
		Model(&database.Email{}).
		Where("id_email = ? AND statut = ?", emailRecord.IDEmail, statusEmailProcessing).
		Updates(updates).Error; err != nil {
		return fmt.Errorf("impossible de programmer le retry de l'email %d: %w", emailRecord.IDEmail, err)
	}

	log.Printf(
		"Email %d en attente d'une nouvelle tentative à %s : %v",
		emailRecord.IDEmail,
		nextAttempt.Format(time.RFC3339),
		sendErr,
	)
	return nil

}

// chargerPiecesJointes récupère les pièces jointes associées à un email.
func (p *Planificateur) chargerPiecesJointes(
	ctx context.Context,
	emailID int64,
) ([]database.PieceJointe, error) {

	var attachments []database.PieceJointe

	err := p.db.WithContext(ctx).
		Where("id_email = ?", emailID).
		Order("id_piece_jointe ASC").
		Find(&attachments).Error

	if err != nil {
		return nil, fmt.Errorf(
			"impossible de charger les pièces jointes de l'email %d : %w",
			emailID,
			err,
		)
	}

	return attachments, nil
}
