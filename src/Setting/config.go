package setting

import (
	"errors"
	"fmt"
	"net/mail"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName                  string
	AppEnv                   string
	AppPort                  int
	SchedulerIntervalSeconds int

	DBHost     string
	DBPort     int
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
	SMTPTLS      bool

	RedisHost string
	RedisPort int

	RedisRateLimitUsername string
	RedisRateLimitPassword string

	RedisCacheUsername string
	RedisCachePassword string
}

// LoadConfig charge et valide les variables d'environnement.
func LoadConfig() (*Config, error) {
	if err := loadEnvironment(); err != nil {
		return nil, err
	}

	// Récupérer les ports
	appPort, err := getIntEnv("APP_PORT", "8080")
	if err != nil {
		return nil, err
	}

	dbPort, err := getIntEnv("DB_PORT", "5432")
	if err != nil {
		return nil, err
	}

	smtpPort, err := getIntEnv("SMTP_PORT", "587")
	if err != nil {
		return nil, err
	}

	redisPort, err := getIntEnv("REDIS_PORT", "6379")
	if err != nil {
		return nil, err
	}

	// Récupérer l'intervalle de passage du planificateur.
	schedulerInterval, err := getIntEnv("SCHEDULER_INTERVAL_SECONDS", "5")
	if err != nil {
		return nil, err
	}

	// Récupérer la configuration TLS SMTP
	smtpTLS, err := strconv.ParseBool(getEnv("SMTP_TLS", "true"))
	if err != nil {
		return nil, fmt.Errorf("SMTP_TLS doit être un booléen valide : %w", err)
	}

	// Construire la configuration
	cfg := &Config{
		// application
		AppName:                  getEnv("APP_NAME", "email-send-API"),
		AppEnv:                   getEnv("APP_ENV", "development"),
		AppPort:                  appPort,
		SchedulerIntervalSeconds: schedulerInterval,

		// base de donnée
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     dbPort,
		DBUser:     getEnv("DB_USER", ""),
		DBPassword: getEnv("DB_PASSWORD", ""),
		DBName:     getEnv("DB_NAME", ""),
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),

		// serveur smtp
		SMTPHost:     getEnv("SMTP_HOST", ""),
		SMTPPort:     smtpPort,
		SMTPUser:     getEnv("SMTP_USER", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", ""),
		SMTPTLS:      smtpTLS,

		// redis
		RedisHost: getEnv("REDIS_HOST", "localhost"),
		RedisPort: redisPort,

		//redis rate limit
		RedisRateLimitUsername: getEnv("REDIS_RATE_LIMIT_USERNAME", ""),
		RedisRateLimitPassword: getEnv("REDIS_RATE_LIMIT_PASSWORD", ""),

		//redis cache

		RedisCacheUsername: getEnv("REDIS_CACHE_USERNAME", ""),
		RedisCachePassword: getEnv("REDIS_CACHE_PASSWORD", ""),
	}

	// Valider la configuration
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// loadEnvironment charge le fichier adapté à l'environnement.
// ENV_FILE permet une sélection explicite; sans cette variable, APP_ENV=test charge automatiquement .env_test.
func loadEnvironment() error {
	envFile := strings.TrimSpace(os.Getenv("ENV_FILE"))

	if envFile != "" {
		if err := godotenv.Load(envFile); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("fichier d'environnement introuvable : %s", envFile)
			}
			return fmt.Errorf("impossible de charger le fichier d'environnement %s: %w", envFile, err)
		}
		return nil
	}

	appEnv := strings.TrimSpace(os.Getenv("APP_ENV"))
	if appEnv == "" {
		baseValues, err := godotenv.Read(".env")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("impossible de lire le fichier .env: %w", err)
		}
		appEnv = strings.TrimSpace(baseValues["APP_ENV"])
	}

	if strings.EqualFold(appEnv, "test") {
		if err := godotenv.Load(".env_test"); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("fichier d'environnement test introuvable : .env_test")
			}
			return fmt.Errorf("impossible de charger le fichier .env_test: %w", err)
		}
	} else if err := godotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("impossible de charger le fichier .env: %w", err)
	}

	return nil
}

// Validate vérifie la validité de la configuration.
func (cfg *Config) Validate() error {

	if cfg == nil {
		return fmt.Errorf("configuration absente")
	}

	// Application
	if cfg.AppPort < 1 || cfg.AppPort > 65535 {
		return fmt.Errorf("APP_PORT invalide")
	}
	// Planificateur
	if cfg.SchedulerIntervalSeconds < 1 {
		return fmt.Errorf("SCHEDULER_INTERVAL_SECONDS doit être supérieur à zéro")
	}
	// Base de données
	if cfg.DBPort < 1 || cfg.DBPort > 65535 {
		return fmt.Errorf("DB_PORT invalide")
	}
	if cfg.DBHost == "" {
		return fmt.Errorf("DB_HOST est requis")
	}
	if cfg.DBUser == "" {
		return fmt.Errorf("DB_USER est requis")
	}
	if cfg.DBName == "" {
		return fmt.Errorf("DB_NAME est requis")
	}

	// SMTP
	if cfg.SMTPHost == "" {
		return fmt.Errorf("SMTP_HOST est requis")
	}

	if cfg.SMTPPort < 1 || cfg.SMTPPort > 65535 {
		return fmt.Errorf("SMTP_PORT invalide")
	}

	if cfg.SMTPUser == "" {
		return fmt.Errorf("SMTP_USER est requis")
	}

	/*	if cfg.SMTPPassword == "" {
		return fmt.Errorf("SMTP_PASSWORD est requis")
	} */

	if cfg.AppEnv != "test" && cfg.SMTPPassword == "" {
		return fmt.Errorf("SMTP_PASSWORD est requis hors environnement de test")
	}

	if cfg.SMTPFrom == "" {
		return fmt.Errorf("SMTP_FROM est requis")
	}
	if _, err := mail.ParseAddress(cfg.SMTPFrom); err != nil {
		return fmt.Errorf("SMTP_FROM invalide: %w", err)
	}
	if cfg.AppEnv != "test" && !cfg.SMTPTLS {
		return fmt.Errorf("SMTP_TLS doit être activé hors environnement de test")
	}

	// Redis
	if cfg.RedisPort < 1 || cfg.RedisPort > 65535 {
		return fmt.Errorf("REDIS_PORT invalide")
	}
	if cfg.RedisHost == "" {
		return fmt.Errorf("REDIS_HOST est requis")
	}
	if cfg.RedisRateLimitUsername == "" {
		return fmt.Errorf("REDIS_RATE_LIMIT_USERNAME est requis")
	}

	if cfg.RedisRateLimitPassword == "" {
		return fmt.Errorf("REDIS_RATE_LIMIT_PASSWORD est requis")
	}
	if cfg.RedisCacheUsername == "" {
		return fmt.Errorf("REDIS_CACHE_USERNAME est requis")
	}
	if cfg.RedisCachePassword == "" {
		return fmt.Errorf("REDIS_CACHE_PASSWORD est requis")
	}
	return nil
}

// getEnv récupère une variable d'environnement.
// Si elle est absente, retourne la valeur par défaut.
func getEnv(key, fallback string) string {

	value := strings.TrimSpace(os.Getenv(key))

	if value == "" {
		return fallback
	}

	return value
}

// getIntEnv récupère une variable d'environnement et la convertit en entier.
func getIntEnv(key, fallback string) (int, error) {

	// Récupérer la valeur de la variable d'environnement ou utiliser la valeur par défaut
	value := getEnv(key, fallback)

	// Convertir la valeur en entier
	result, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s doit être un entier valide : %w", key, err)
	}

	// Vérifier que le port est compris entre 1 et 65535
	if result < 1 || result > 65535 {
		return 0, fmt.Errorf("%s doit être compris entre 1 et 65535", key)
	}

	return result, nil
}
