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

		role, permissions, err := applicationRoleAndPermissions(db, setting.RoleUser)
		if err != nil {
			log.Printf("Impossible de charger le rôle par défaut : %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Erreur lors de la création de l'application."})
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
			IDRole:       role.IDRole,
			APIKeyHash:   apiKeyHash,
			Statut:       "ACTIF",
			DateCreation: time.Now().UTC(),
		}

		application.Permissions = make([]database.ApplicationPermission, len(permissions))
		for i, permission := range permissions {
			application.Permissions[i] = database.ApplicationPermission{Permission: permission}
		}

		// Enregistrement atomique de l'application et de ses permissions.
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Omit("Role", "Permissions").Create(&application).Error; err != nil {
				return err
			}
			for i := range application.Permissions {
				application.Permissions[i].IDApplication = application.IDApplication
			}
			if len(application.Permissions) > 0 {
				return tx.Create(&application.Permissions).Error
			}
			return nil
		}); err != nil {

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
		application.Role = role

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
				"role":           application.Role,
				"permissions":    application.Permissions,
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
		if setting.IsAdmin(c) {
			var applications []database.Application
			if err := db.Preload("Role").Preload("Permissions").
				Order("id_application ASC").Find(&applications).Error; err != nil {
				log.Printf("Impossible de consulter les applications : %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{
					"success": false,
					"message": "Erreur lors de la consultation des applications.",
				})
				return
			}
			c.JSON(http.StatusOK, gin.H{"success": true, "data": applications})
			return
		}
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

			if err := db.Preload("Role").Preload("Permissions").
				First(&application, "id_application = ?", applicationID).Error; err != nil {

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
				"role":           application.Role,
				"permissions":    application.Permissions,
				"statut":         application.Statut,
				"date_creation":  application.DateCreation,
			},
		})
	}

}

// UpdateApplicationHandler permet à l'administrateur de modifier le rôle et les permissions.
func UpdateApplicationHandler(db *gorm.DB, cacheService *redis.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {
		applicationID, err := strconv.ParseInt(c.Param("id_application"), 10, 64)
		if err != nil || applicationID < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Identifiant d'application invalide."})
			return
		}

		var dto database.UpdateApplicationDTO
		if err := c.ShouldBindJSON(&dto); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Données invalides.", "error": err.Error()})
			return
		}
		role, permissions, err := applicationRoleAndPermissions(db, dto.Role)
		if err != nil {
			if errors.Is(err, errInvalidApplicationAccess) {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
			} else {
				log.Printf("Impossible de valider le rôle de l'application %d : %v", applicationID, err)
				c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Erreur lors de la validation du rôle."})
			}
			return
		}

		var application database.Application
		err = db.Transaction(func(tx *gorm.DB) error {
			if err := tx.First(&application, "id_application = ?", applicationID).Error; err != nil {
				return err
			}
			if err := tx.Model(&application).Update("id_role", role.IDRole).Error; err != nil {
				return err
			}
			if err := tx.Where("id_application = ?", applicationID).
				Delete(&database.ApplicationPermission{}).Error; err != nil {
				return err
			}
			newPermissions := make([]database.ApplicationPermission, len(permissions))
			for i, permission := range permissions {
				newPermissions[i] = database.ApplicationPermission{
					IDApplication: applicationID,
					Permission:    permission,
				}
			}
			if len(newPermissions) > 0 {
				if err := tx.Create(&newPermissions).Error; err != nil {
					return err
				}
			}
			application.IDRole = role.IDRole
			application.Role = role
			application.Permissions = newPermissions
			return nil
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Application introuvable."})
			return
		}
		if err != nil {
			log.Printf("Impossible de modifier l'application %d : %v", applicationID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Erreur lors de la modification de l'application."})
			return
		}

		if cacheService != nil {
			if err := cacheService.Delete(c, fmt.Sprintf("application:%d", applicationID)); err != nil {
				log.Printf("Impossible d'invalider le cache de l'application %d : %v", applicationID, err)
			}
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "message": "Application modifiée avec succès.", "data": application})
	}
}

var errInvalidApplicationAccess = errors.New("rôle d'application invalide")

func applicationRoleAndPermissions(db *gorm.DB, roleName string) (database.Role, []string, error) {
	roleName = strings.ToUpper(strings.TrimSpace(roleName))
	permissions := setting.PermissionsForRole(roleName)
	if len(permissions) == 0 {
		return database.Role{}, nil, fmt.Errorf("%w: le rôle doit être USER ou MODERATOR.", errInvalidApplicationAccess)
	}

	var role database.Role
	if err := db.Where("nom_role = ?", roleName).First(&role).Error; err != nil {
		return database.Role{}, nil, err
	}
	return role, permissions, nil
}

// DeleteApplicationHandler supprime une application et ses emails dans une transaction.
func DeleteApplicationHandler(db *gorm.DB, cacheService *redis.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Récupération de l'identifiant demandé.
		applicationID, err := strconv.ParseInt(c.Param("id_application"), 10, 64)

		if err != nil || applicationID < 1 {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Identifiant d'application invalide.",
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
