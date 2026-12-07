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
		setting.APIKeyAuth(db, adminAPIKey),
		middleware.RateLimitByApplication(appLimit))

	{
		protected.POST("/applications/liste",
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator),
			ListApplicationsHandler(db, cacheService))
		protected.PUT("/applications/:id_application",
			middleware.RequireAdmin(),
			UpdateApplicationHandler(db, cacheService))
		protected.POST("/applications/supprimer/:id_application",
			middleware.RequireAdmin(),
			DeleteApplicationHandler(db, cacheService))

		protected.POST("/emails",
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator),
			middleware.RequirePermission(middleware.PermissionEmailCreate),
			AddEmailHandler(db, smtpClient))
		protected.POST("/emails/liste",
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator),
			middleware.RequirePermission(middleware.PermissionEmailRead),
			ListEmailsHandler(db))
		protected.POST("/emails/supprimer/:id_email",
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator),
			middleware.RequirePermission(middleware.PermissionEmailDelete),
			DeleteEmailHandler(db))

		protected.POST("/tentatives",
			middleware.RequireRole(middleware.RoleUser, middleware.RoleModerator),
			middleware.RequirePermission(middleware.PermissionAttemptRead),
			ListAttemptsHandler(db))
	}
}
