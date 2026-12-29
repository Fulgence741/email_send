package setting

import (
	"fmt"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName                  string
	AppEnv                   string
	AppPort                  int
	SchedulerIntervalSeconds int

	DBHost            string
	DBPort            int
	DBUser            string
	DBPassword        string
	DBName            string
	DBSSLMode         string
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration
	DBConnMaxIdleTime time.Duration

	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
	SMTPTLS      bool
	SMTPPoolSize int

	RedisHost         string
	RedisPort         int
	RedisPoolSize     int
	RedisMinIdleConns int
	RedisMaxRetries   int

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
	schedulerInterval, err := getIntEnv("SCHEDULER_INTERVAL_SECONDS", "1 ")
	if err != nil {
		return nil, err
	}

	dbMaxOpenConns, err := getIntEnv("DB_MAX_OPEN_CONNS", "25")
	if err != nil {
		return nil, err
	}
	dbMaxIdleConns, err := getIntEnv("DB_MAX_IDLE_CONNS", "10")
	if err != nil {
		return nil, err
	}
	dbConnMaxLifetime, err := getDurationEnv("DB_CONN_MAX_LIFETIME", "30m")
	if err != nil {
		return nil, err
	}
	dbConnMaxIdleTime, err := getDurationEnv("DB_CONN_MAX_IDLE_TIME", "5m")
	if err != nil {
		return nil, err
	}

	smtpPoolSize, err := getIntEnv("SMTP_POOL_SIZE", "5")
	if err != nil {
		return nil, err
	}

	redisPoolSize, err := getIntEnv("REDIS_POOL_SIZE", "20")
	if err != nil {
		return nil, err
	}
	redisMinIdleConns, err := getIntEnv("REDIS_MIN_IDLE_CONNS", "5")
	if err != nil {
		return nil, err
	}
	redisMaxRetries, err := getIntEnv("REDIS_MAX_RETRIES", "3")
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
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBPort:            dbPort,
		DBUser:            getEnv("DB_USER", ""),
		DBPassword:        getEnv("DB_PASSWORD", ""),
		DBName:            getEnv("DB_NAME", ""),
		DBSSLMode:         getEnv("DB_SSLMODE", "disable"),
		DBMaxOpenConns:    dbMaxOpenConns,
		DBMaxIdleConns:    dbMaxIdleConns,
		DBConnMaxLifetime: dbConnMaxLifetime,
		DBConnMaxIdleTime: dbConnMaxIdleTime,

		// serveur smtp
		SMTPHost:     getEnv("SMTP_HOST", ""),
		SMTPPort:     smtpPort,
		SMTPUser:     getEnv("SMTP_USER", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", ""),
		SMTPTLS:      smtpTLS,
		SMTPPoolSize: smtpPoolSize,

		// redis
		RedisHost:         getEnv("REDIS_HOST", "localhost"),
		RedisPort:         redisPort,
		RedisPoolSize:     redisPoolSize,
		RedisMinIdleConns: redisMinIdleConns,
		RedisMaxRetries:   redisMaxRetries,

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
func loadEnvironment() error {
	if err := godotenv.Load(".env"); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("impossible de charger le fichier .env: %w", err)
	}
	return nil
}

// Validate vérifie la validité de la configuration.
func (cfg *Config) Validate() error {
	if cfg == nil {
		return fmt.Errorf("configuration absente")
	}

	cfg.AppEnv = strings.ToLower(strings.TrimSpace(cfg.AppEnv))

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
	if cfg.DBMaxIdleConns > cfg.DBMaxOpenConns {
		return fmt.Errorf("DB_MAX_IDLE_CONNS ne peut pas dépasser DB_MAX_OPEN_CONNS")
	}
	if cfg.DBConnMaxLifetime <= 0 {
		return fmt.Errorf("DB_CONN_MAX_LIFETIME doit être supérieur à zéro")
	}
	if cfg.DBConnMaxIdleTime <= 0 {
		return fmt.Errorf("DB_CONN_MAX_IDLE_TIME doit être supérieur à zéro")
	}

	// SMTP
	if cfg.SMTPHost == "" {
		return fmt.Errorf("SMTP_HOST est requis")
	}

	if cfg.SMTPPort < 1 || cfg.SMTPPort > 65535 {
		return fmt.Errorf("SMTP_PORT invalide")
	}

	cfg.SMTPUser = strings.TrimSpace(cfg.SMTPUser)
	if cfg.SMTPUser != "" && cfg.SMTPPassword == "" {
		return fmt.Errorf("SMTP_PASSWORD est requis est défini")
	}

	if cfg.SMTPFrom == "" {
		return fmt.Errorf("SMTP_FROM est requis")
	}
	if _, err := mail.ParseAddress(cfg.SMTPFrom); err != nil {
		return fmt.Errorf("SMTP_FROM invalide: %w", err)
	}
	if cfg.SMTPPoolSize < 1 {
		return fmt.Errorf("SMTP_POOL_SIZE doit être supérieur à zéro")
	}

	// Redis
	if cfg.RedisPort < 1 || cfg.RedisPort > 65535 {
		return fmt.Errorf("REDIS_PORT invalide")
	}
	if cfg.RedisHost == "" {
		return fmt.Errorf("REDIS_HOST est requis")
	}
	if cfg.RedisMinIdleConns > cfg.RedisPoolSize {
		return fmt.Errorf("REDIS_MIN_IDLE_CONNS ne peut pas dépasser REDIS_POOL_SIZE")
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

func getDurationEnv(key, fallback string) (time.Duration, error) {
	value := getEnv(key, fallback)
	result, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s doit être une durée valide : %w", key, err)
	}
	return result, nil
}
