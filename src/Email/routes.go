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
	appLimit *middleware.RateLimiter) {

	api := router.Group("/v1")
	api.Use(middleware.RateLimitByIP(ipLimiter))
	// Routes publiques
	public := api.Group("")
	{
		public.POST("/applications", AddApplicationHandler(db, cacheService))
	}

	// Routes protégées par clé API
	protected := api.Group("")
	protected.Use(
		setting.APIKeyAuth(db),
		middleware.RateLimitByApplication(appLimit))

	{
		protected.POST("/applications/liste", ListApplicationsHandler(db, cacheService))
		protected.POST("/applications/supprimer/:id_application", DeleteApplicationHandler(db, cacheService))

		protected.POST("/emails", AddEmailHandler(db, smtpClient))
		protected.POST("/emails/liste", ListEmailsHandler(db, cacheService))
		protected.POST("/emails/supprimer/:id_email", DeleteEmailHandler(db))

		protected.POST("/tentatives", ListAttemptsHandler(db, cacheService))
	}
}
