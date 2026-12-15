package main

import (
	"log"
	"strconv"
	"time"

	email "email-send-API/src/Email"
	redisCache "email-send-API/src/Redis"
	setting "email-send-API/src/Setting"
	"email-send-API/src/database"
	"email-send-API/src/middleware"

	"net/http"

	"github.com/gin-gonic/gin"
)

func main() {

	// Charger la configuration.
	cfg, err := setting.LoadConfig()
	if err != nil {
		log.Fatalf("Erreur chargement configuration : %v", err)
	}

	// Connexion PostgreSQL.
	db, err := database.ConnectDB(cfg)
	if err != nil {
		log.Fatal(err)
	}

	// Fermer proprement PostgreSQL.
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer sqlDB.Close()

	// Client Redis dédié au Rate Limiting.
	rateLimitRedis, err := redisCache.NewRateLimitRedisClient(cfg)
	if err != nil {
		log.Fatal("Erreur Redis Rate Limit :", err)
	}
	defer rateLimitRedis.Close()

	// Client Redis dédié au Cache.
	cacheRedisClient, err := redisCache.NewCacheRedisClient(cfg)
	if err != nil {
		log.Fatal("Erreur Redis Cache :", err)
	}
	defer cacheRedisClient.Close()

	// Initialisation du service Cache.
	cacheService, err := redisCache.Newcache(cacheRedisClient)
	if err != nil {
		log.Fatal("Erreur initialisation Cache :", err)
	}

	// Initialiser le Rate Limiter par IP.
	ipLimiter, err := middleware.NewRateLimiter(
		rateLimitRedis,
		60,
		time.Minute,
	)
	if err != nil {
		log.Fatal("Erreur rate limit par IP :", err)
	}

	// Initialiser le Rate Limiter par application.
	appLimiter, err := middleware.NewRateLimiter(
		rateLimitRedis,
		60,
		time.Minute,
	)
	if err != nil {
		log.Fatal("Erreur rate limit par application :", err)
	}

	// Initialiser Gin.
	router := gin.Default()

	// Création du client SMTP.
	smtpClient := email.NewSMTPClient(cfg)

	// Enregistrement des routes.
	email.RegisterRoutes(
		router,
		db,
		smtpClient,
		cacheService,
		ipLimiter,
		appLimiter,
	)

	// Démarrer le serveur.
	server := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.AppPort), // Port du serveur.
		Handler:           router,                          // Gestionnaire HTTP.
		ReadHeaderTimeout: 5 * time.Second,                 // Délai d'attente pour la lecture des en-têtes HTTP.
		ReadTimeout:       15 * time.Second,                // Délai d'attente pour la lecture de la requête HTTP.
		WriteTimeout:      30 * time.Second,                // Délai d'attente pour l'écriture de la réponse HTTP.
		IdleTimeout:       60 * time.Second,                // Délai d'attente pour les connexions inactives.
	}

	// Démarrer le serveur HTTP.
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}

}
