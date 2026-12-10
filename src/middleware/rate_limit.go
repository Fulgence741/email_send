package middleware

import (
	"context"
	setting "email-send-API/src/Setting"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// les éléments neccessaire au fonctionnement du rate limit
type RateLimiter struct {
	client *redis.Client
	limit  int
	window time.Duration
}

// construction de script lua pour gérer le nombre de requetes

var allowRequestScript = redis.NewScript(`
	local count = redis.call("INCR", KEYS[1])
	if count == 1 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
	end
	return count
`)

// Creation du rate limit et configuraation

func NewRateLimiter(client *redis.Client, limit int, window time.Duration) (*RateLimiter, error) {
	if client == nil {
		return nil, fmt.Errorf("Client redis absent")
	}
	// Vérifier que la limite et la fenêtre sont valides
	if limit < 1 {
		return nil, fmt.Errorf("La limite de requête doit être positive")
	}
	// Vérifier que la fenêtre est positive
	if window.Milliseconds() < 1 {
		return nil, fmt.Errorf("la fenêtre du rate limit doit durer au moins une milliseconde")
	}

	// Créer une instance de RateLimiter avec les paramètres fournis
	return &RateLimiter{
			client: client,
			limit:  limit,
			window: window,
		},

		nil
}

//Determiner si un requêtes respectes les normes et si elle peut être autorisée

func (limiter *RateLimiter) Allow(ctx context.Context, key string) (bool, error) {
	if limiter == nil || limiter.client == nil {
		return false, fmt.Errorf("Rate limit redis non initialisée")
	}
	// Vérifier que la clé n'est pas vide
	if key == "" {
		return false, fmt.Errorf("Clé rate limit absente")

	}
	// Exécuter le script Lua pour incrémenter le compteur et vérifier si la requête est autorisée
	count, err := allowRequestScript.Run(
		ctx,
		limiter.client,
		[]string{key},
		limiter.window.Milliseconds()).Int64()
	if err != nil {
		return false, fmt.Errorf("impossible de vérifier le rate limit: %w", err)
	}
	return count <= int64(limiter.limit), nil
}

// Determiner le delais d'attente avant ressaie

func (limiter *RateLimiter) RetryAfterSeconds() int {
	// Si le rate limiter n'est pas initialisé ou si la fenêtre est invalide, retourner 60 secondes par défaut
	if limiter == nil || limiter.window <= 0 {
		return 60
	}

	return int((limiter.window + time.Second - 1) / time.Second)
}

//Configurer le rate limit par IP

func RateLimitByIP(limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, err := limiter.Allow(c.Request.Context(), "rate_limit:ip:"+c.ClientIP())
		if err != nil {
			log.Printf("rate limit par IP indisponible: %v", err)
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error": "service temporairement indisponible",
			})
			return
		}
		// Si la requête dépasse le rate limit, renvoyer une réponse 429 Too Many Requests
		if !ok {
			c.Header("Retry-After", strconv.Itoa(limiter.RetryAfterSeconds()))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Trop de tentatives, ressayez plus tard",
			})
			return
		}
		c.Next()
	}
}

// configuraation de rate limit par application authentifiée
func RateLimitByApplication(limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		applicationID, ok := setting.AuthenticatedApplicationID(c)
		// Si l'application n'est pas authentifiée, renvoyer une réponse 401 Unauthorized
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "application non authentifiée",
			})
			return
		}
		// Construire la clé de rate limit spécifique à l'application
		key := "rate_limit:application:" + strconv.FormatInt(applicationID, 10)

		// Vérifier si la requête est autorisée par le rate limit
		ok, err := limiter.Allow(c.Request.Context(), key)
		if err != nil {
			log.Printf("rate limit par application indisponible: %v", err)
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error": "Service temporairement indisponible",
			})
			return
		}
		// Si la requête dépasse le rate limit, renvoyer une réponse 429 Too Many Requests
		if !ok {
			c.Header("Retry-After", strconv.Itoa(limiter.RetryAfterSeconds()))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Trop de tentatives, ressayez plus tard",
			})
			return
		}
		// Si la requête est autorisée, passer au middleware suivant
		c.Next()
	}
}
