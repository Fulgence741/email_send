package email

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	setting "email-send-API/src/Setting"
	"email-send-API/src/database"

	redis "email-send-API/src/Redis"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AddApplicationHandler crée une application et ne révèle sa clé API qu'une seule fois.
func AddApplicationHandler(db *gorm.DB, cacheService *redis.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {

		var dto database.CreateApplicationDTO

		// Récupération des données JSON.
		if err := c.ShouldBindJSON(&dto); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Données invalides.",
				"error":   err.Error(),
			})
			return
		}

		// Validation du nom.
		dto.Nom = strings.TrimSpace(dto.Nom)

		if dto.Nom == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Le nom de l'application est obligatoire.",
			})
			return
		}

		// Génération de la clé API et de son hash.
		apiKey, apiKeyHash, err := setting.GenerateAPIKey()
		if err != nil {
			log.Printf("Impossible de générer une clé API : %v", err)

			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur interne.",
			})
			return
		}

		// Création de l'application.
		application := database.Application{
			Nom:          dto.Nom,
			APIKeyHash:   apiKeyHash,
			Statut:       "ACTIF",
			DateCreation: time.Now().UTC(),
		}

		// Enregistrement dans la base de données.
		if err := db.Create(&application).Error; err != nil {

			if errors.Is(err, gorm.ErrDuplicatedKey) {
				c.JSON(http.StatusConflict, gin.H{
					"success": false,
					"message": "Une application porte déjà ce nom.",
				})
				return
			}

			log.Printf("Impossible de créer l'application : %v", err)

			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de la création de l'application.",
			})
			return
		}

		// Mise en cache Redis.
		cacheKey := fmt.Sprintf("application:%d", application.IDApplication)

		if cacheService != nil {
			if err := cacheService.Set(c, cacheKey, application, 30*time.Minute); err != nil {
				log.Printf("Impossible de mettre l'application en cache : %v", err)
			}
		}

		// Retour de la clé API une seule fois.
		c.JSON(http.StatusCreated, gin.H{
			"success": true,
			"message": "Application créée avec succès.",
			"data": gin.H{
				"id_application": application.IDApplication,
				"nom":            application.Nom,
				"statut":         application.Statut,
				"date_creation":  application.DateCreation,
				"api_key":        apiKey,
			},
		})
	}

}

// ListApplicationsHandler retourne l'application authentifiée sans exposer son hash API.
func ListApplicationsHandler(db *gorm.DB, cacheService *redis.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {

		applicationID, ok := setting.AuthenticatedApplicationID(c)
		if !ok {
			log.Printf("Identifiant d'application absent après authentification")

			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de l'authentification.",
			})
			return
		}

		cacheKey := fmt.Sprintf("application:%d", applicationID)

		var application database.Application
		foundInCache := false

		// Vérification du cache Redis.
		// compatible avec cette signature.
		if cacheService != nil {
			found, err := cacheService.Get(c, cacheKey, &application)

			if err != nil {
				log.Printf("Erreur lecture Redis : %v", err)
			} else if found {
				foundInCache = true
			}
		}

		// Si l'application n'existe pas dans Redis, consultation PostgreSQL.
		if !foundInCache {

			if err := db.First(&application, "id_application = ?", applicationID).Error; err != nil {

				if errors.Is(err, gorm.ErrRecordNotFound) {
					c.JSON(http.StatusNotFound, gin.H{
						"success": false,
						"message": "Application introuvable.",
					})
					return
				}

				log.Printf("Impossible de consulter l'application : %v", err)

				c.JSON(http.StatusInternalServerError, gin.H{
					"success": false,
					"message": "Erreur lors de la consultation de l'application.",
				})
				return
			}

			// Enregistrement dans Redis.
			if cacheService != nil {
				if err := cacheService.Set(c, cacheKey, application, 30*time.Minute); err != nil {
					log.Printf("Impossible de mettre l'application en cache : %v", err)
				}
			}
		}

		// Réponse contrôlée pour ne pas exposer APIKeyHash.
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": gin.H{
				"id_application": application.IDApplication,
				"nom":            application.Nom,
				"statut":         application.Statut,
				"date_creation":  application.DateCreation,
			},
		})
	}

}

// DeleteApplicationHandler supprime une application et ses emails dans une transaction.
func DeleteApplicationHandler(db *gorm.DB, cacheService *redis.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {

		// Récupération de l'identifiant authentifié.
		authenticatedID, ok := setting.AuthenticatedApplicationID(c)
		if !ok {
			log.Printf("Identifiant d'application absent après authentification")

			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de l'authentification.",
			})
			return
		}

		// Récupération de l'identifiant demandé.
		applicationID, err := strconv.ParseInt(c.Param("id_application"), 10, 64)

		if err != nil || applicationID < 1 {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Identifiant d'application invalide.",
			})
			return
		}

		// Une application ne peut supprimer qu'elle-même.
		if applicationID != authenticatedID {
			c.JSON(http.StatusNotFound, gin.H{
				"success": false,
				"message": "Application introuvable.",
			})
			return
		}

		var attachments []database.PieceJointe

		// Transaction SQL.
		err = db.Transaction(func(tx *gorm.DB) error {

			var application database.Application

			if err := tx.First(&application, "id_application = ?", applicationID).Error; err != nil {
				return err
			}

			// Récupération des pièces jointes avant suppression des emails.
			if err := tx.Model(&database.PieceJointe{}).
				Joins("JOIN emails ON emails.id_email = pieces_jointes.id_email").
				Where("emails.id_application = ?", applicationID).
				Find(&attachments).Error; err != nil {
				return err
			}

			// Suppression des emails.
			// Les relations enfants doivent disposer de contraintes ON DELETE CASCADE.
			if err := tx.Where("id_application = ?", applicationID).
				Delete(&database.Email{}).Error; err != nil {
				return err
			}

			// Suppression de l'application.
			if err := tx.Delete(&application).Error; err != nil {
				return err
			}

			return nil
		})

		// Gestion des erreurs de transaction.
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"success": false,
				"message": "Application introuvable.",
			})
			return
		}

		// Gestion des autres erreurs de transaction.
		if err != nil {
			log.Printf("Impossible de supprimer l'application %d : %v", applicationID, err)

			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de la suppression de l'application.",
			})
			return
		}

		// Suppression du cache Redis après validation de la transaction.
		cacheKey := fmt.Sprintf("application:%d", applicationID)

		if cacheService != nil {
			if err := cacheService.Delete(c, cacheKey); err != nil {
				log.Printf("Impossible de supprimer le cache de l'application %d : %v", applicationID, err)
			}
		}

		// Suppression physique des pièces jointes.
		for _, attachment := range attachments {

			if attachment.CheminFichier == "" {
				continue
			}

			// Suppression du fichier de pièce jointe.
			if err := os.Remove(attachment.CheminFichier); err != nil && !os.IsNotExist(err) {
				log.Printf(
					"Impossible de supprimer la pièce jointe %q : %v",
					attachment.CheminFichier,
					err,
				)
			}
		}

		// Réponse de succès.
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "Application supprimée avec succès.",
		})
	}

}
