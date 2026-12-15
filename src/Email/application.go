package email

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	redis "email-send-API/src/Redis"
	setting "email-send-API/src/Setting"
	"email-send-API/src/database"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AddApplicationHandler enregistre une application et ne révèle sa clé API qu'une seule fois.
func AddApplicationHandler(db *gorm.DB, cacheService *redis.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {
		var dto database.CreateApplicationDTO
		if err := c.ShouldBindJSON(&dto); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Données invalides.",
				"error":   err.Error(),
			})
			return
		}
		// Nettoyage du nom de l'application.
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

		// Création de l'application dans la base de données.
		application := database.Application{
			Nom:          dto.Nom,
			APIKeyHash:   apiKeyHash,
			Statut:       "ACTIF",
			DateCreation: time.Now().UTC(),
		}
		// Enregistrement de l'application dans la base de données.
		if err := db.Create(&application).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				c.JSON(http.StatusConflict, gin.H{
					"success": false,
					"message": "Une application porte déjà ce nom.",
				})
				return
			}
			// Gestion des autres erreurs.
			log.Printf("Impossible de créer l'application : %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de la création de l'application.",
			})
			return
		}

		// Mettre l'application en cache pour 30 minutes si le service de cache est disponible.
		if cacheService != nil {
			cacheKey := fmt.Sprintf("application:%d", application.IDApplication)
			if err := cacheService.Set(c, cacheKey, application, 30*time.Minute); err != nil {
				log.Printf("Impossible de mettre l'application en cache : %v", err)
			}
		}

		// Réponse avec succès et la clé API.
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

// ListApplicationsHandler retourne uniquement l'application authentifiée.
func ListApplicationsHandler(db *gorm.DB, cacheService *redis.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {
		applicationID, ok := setting.AuthenticatedApplicationID(c)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Erreur lors de l'authentification.",
			})
			return
		}

		// Vérification du cache avant de consulter la base de données.
		cacheKey := fmt.Sprintf("application:%d", applicationID)
		var application database.Application
		foundInCache := false
		if cacheService != nil {
			found, err := cacheService.Get(c, cacheKey, &application)
			if err != nil {
				log.Printf("Erreur lecture Redis : %v", err)
			} else {
				foundInCache = found
			}
		}

		// Si l'application n'est pas trouvée dans le cache, la récupérer depuis la base de données.
		if !foundInCache {
			if err := db.First(&application, "id_application = ?", applicationID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					c.JSON(http.StatusNotFound, gin.H{
						"success": false,
						"message": "Application introuvable.",
					})
					return
				}
				// Gestion des autres erreurs.
				log.Printf("Impossible de consulter l'application %d : %v", applicationID, err)
				c.JSON(http.StatusInternalServerError, gin.H{
					"success": false,
					"message": "Erreur lors de la consultation de l'application.",
				})
				return
			}
			// Mettre l'application en cache pour 30 minutes si le service de cache est disponible.
			if cacheService != nil {
				if err := cacheService.Set(c, cacheKey, application, 30*time.Minute); err != nil {
					log.Printf("Impossible de mettre l'application en cache : %v", err)
				}
			}
		}

		// Réponse avec succès et les détails de l'application.
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data":    application,
		})
	}
}
