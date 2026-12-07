package email

import (
	redisCache "email-send-API/src/Redis"
	setting "email-send-API/src/Setting"
	"email-send-API/src/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes enregistre les routes de l'API.
func RegisterRoutes(
	router *gin.Engine,
	db *gorm.DB,
	smtpClient *SMTPClient,
	cacheService *redisCache.Cache,
	ipLimiter *middleware.RateLimiter,
	appLimit *middleware.RateLimiter,
	adminAPIKey string) {

	api := router.Group("/v1")
	api.Use(middleware.RateLimitByIP(ipLimiter))
	// L'inscription d'une application est publique et limitée par adresse IP.
	api.POST("/applications", AddApplicationHandler(db, cacheService))

	// Routes protégées par clé API.
	protected := api.Group("")
	protected.Use(
		setting.APIKeyAuth(db, adminAPIKey),         // Protection par clé API
		middleware.RateLimitByApplication(appLimit)) // Limitation par application

	{
		protected.POST("/applications/liste", // Liste des applications
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator), // Vérification du rôle
			ListApplicationsHandler(db, cacheService))                             // Gestionnaire de la liste des applications
		protected.POST("/applications/:id_application", // Mise à jour d'une application
			middleware.RequireAdmin(),                  // Vérification du rôle administrateur
			UpdateApplicationHandler(db, cacheService)) // Gestionnaire de mise à jour d'une application
		protected.POST("/applications/supprimer/:id_application", // Suppression d'une application
			middleware.RequireAdmin(),                  // Vérification du rôle administrateur
			DeleteApplicationHandler(db, cacheService)) // Gestionnaire de suppression d'une application

		protected.POST("/emails", // Création d'un email
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator), // Vérification du rôle
			middleware.RequirePermission(middleware.PermissionEmailCreate),        // Vérification de la permission
			AddEmailHandler(db, smtpClient))                                       // Gestionnaire de création d'un email
		protected.POST("/emails/liste", // Liste des emails
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator), // Vérification du rôle
			middleware.RequirePermission(middleware.PermissionEmailRead),          // Vérification de la permission
			ListEmailsHandler(db)) // Gestionnaire de la liste des emails
		protected.POST("/emails/supprimer/:id_email", // Suppression d'un email
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator), // Vérification du rôle
			middleware.RequirePermission(middleware.PermissionEmailDelete),        // Vérification de la permission
			DeleteEmailHandler(db)) // Gestionnaire de suppression d'un email

		protected.POST("/tentatives", // Liste des tentatives d'envoi d'email
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator), // Vérification du rôle
			middleware.RequirePermission(middleware.PermissionAttemptRead),        // Vérification de la permission
			ListAttemptsHandler(db)) // Gestionnaire de la liste des tentatives d'envoi d'email
		protected.POST("/tentatives/liste", // Liste des tentatives d'envoi d'email
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator), // Vérification du rôle
			middleware.RequirePermission(middleware.PermissionAttemptRead),        // Vérification de la permission
			ListAttemptsHandler(db))
	}
}
