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
type configurationPlanificateur struct{ Intervalle time.Duration }

// Planificateur contient les dépendances nécessaires  au traitement automatique des emails.
type Planificateur struct {
	db         *gorm.DB
	smtpClient *SMTPClient
	config     configurationPlanificateur
}

// NewPlanificateur prépare le planificateur sans le démarrer.
func NewPlanificateur(
	db *gorm.DB,
	smtpClient *SMTPClient,
	config configurationPlanificateur) (*Planificateur, error) {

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

	return fmt.Errorf("traitement individuel d'un email à implémenter")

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
