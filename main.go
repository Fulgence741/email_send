package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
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
	// Charger la configuration avant toute initialisation.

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
		80000,
		time.Minute,
	)
	if err != nil {
		log.Fatal("Erreur rate limit par IP :", err)
	}

	// Initialiser le Rate Limiter par application.
	appLimiter, err := middleware.NewRateLimiter(
		rateLimitRedis,
		80000,
		time.Minute,
	)
	if err != nil {
		log.Fatal("Erreur rate limit par application :", err)
	}

	// Initialiser Gin.
	router := gin.Default()

	// Création du client SMTP.
	smtpClient := email.NewSMTPClient(cfg)
	defer smtpClient.Close()

	// Enregistrement des routes.
	email.RegisterRoutes(
		router,
		db,
		smtpClient,
		cacheService,
		ipLimiter,
		appLimiter,
	)

	// Préparer le planificateur d'envoi avec l'intervalle configuré.
	planificateur, err := email.NewPlanificateur(
		db,
		smtpClient,
		email.PlanificateurConfig{
			Intervalle: time.Duration(cfg.SchedulerIntervalSeconds) * time.Second,
		},
	)
	if err != nil {
		log.Fatal("Erreur initialisation planificateur :", err)
	}

	// Écouter les signaux d'arrêt pour arrêter proprement le serveur et le planificateur.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Lancer le planificateur dans une goroutine indépendante du serveur HTTP.
	go func() {
		if err := planificateur.Demarrer(ctx); err != nil {
			log.Printf("Erreur du planificateur d'emails : %v", err)
		}
	}()

	// Démarrer le serveur.
	server := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.AppPort), // Port du serveur.
		Handler:           router,                          // Gestionnaire HTTP.
		ReadHeaderTimeout: 5 * time.Second,                 // Délai d'attente pour la lecture des en-têtes HTTP.
		ReadTimeout:       15 * time.Second,                // Délai d'attente pour la lecture de la requête HTTP.
		WriteTimeout:      30 * time.Second,                // Délai d'attente pour l'écriture de la réponse HTTP.
		IdleTimeout:       60 * time.Second,                // Délai d'attente pour les connexions inactives.
	}

	// Démarrer le serveur HTTP dans une goroutine.
	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	// Attendre soit une erreur serveur, soit un signal d'arrêt.
	select {
	case err := <-serverErrors:
		if err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	case <-ctx.Done():
		// Arrêter les nouvelles connexions avec un délai raisonnable.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Arrêt HTTP forcé : %v", err)
		}
	}

}
