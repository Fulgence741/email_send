package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// Cache contient les paramètres du service de cache Redis.
type Cache struct {
	client *redis.Client
	prefix string
}

// NewCache crée une nouvelle instance du service de cache Redis.
func Newcache(client *redis.Client) (*Cache, error) {
	if client == nil {
		return nil, fmt.Errorf("client Redis absent")
	}

	// Vérifier la connexion à Redis
	return &Cache{
		client: client,
		prefix: "email-send:cache:",
	}, nil

}

// Construction d'une clé Redis.
func (c *Cache) buildkey(key string) string {
	return c.prefix + key
}

// Récupération du contexte HTTP.
func requestContext(ctx *gin.Context) (context.Context, error) {
	if ctx == nil || ctx.Request == nil {
		return nil, fmt.Errorf("contexte HTTP absent")
	}

	return ctx.Request.Context(), nil

}

// Enregistrement des données.
func (c *Cache) Set(ctx *gin.Context, key string, value interface{}, vie time.Duration) error {

	if c == nil || c.client == nil {
		return fmt.Errorf("client Redis indisponible")
	}

	if key == "" {
		return fmt.Errorf("clé cache absente")
	}

	if vie <= 0 {
		return fmt.Errorf("la durée de vie du cache doit être positive")
	}

	requestCtx, err := requestContext(ctx)
	if err != nil {
		return err
	}

	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("impossible d'encoder les données : %w", err)
	}

	if err := c.client.Set(
		requestCtx,
		c.buildkey(key),
		data,
		vie,
	).Err(); err != nil {
		return fmt.Errorf("impossible d'enregistrer dans Redis : %w", err)
	}

	return nil

}

// Récupération des données.
func (c *Cache) Get(ctx *gin.Context, key string, destination interface{}) (bool, error) {

	if c == nil || c.client == nil {
		return false, fmt.Errorf("client Redis indisponible")
	}

	if key == "" {
		return false, fmt.Errorf("clé cache absente")
	}

	if destination == nil {
		return false, fmt.Errorf("destination absente")
	}

	requestCtx, err := requestContext(ctx)
	if err != nil {
		return false, err
	}

	data, err := c.client.Get(
		requestCtx,
		c.buildkey(key),
	).Bytes()

	if err == redis.Nil {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("impossible de récupérer le cache : %w", err)
	}

	if err := json.Unmarshal(data, destination); err != nil {
		return false, fmt.Errorf("impossible de décoder le cache : %w", err)
	}

	return true, nil

}

// Suppression d'une donnée.
func (c *Cache) Delete(ctx *gin.Context, key string) error {

	if c == nil || c.client == nil {
		return fmt.Errorf("client Redis indisponible")
	}

	if key == "" {
		return fmt.Errorf("clé cache absente")
	}

	requestCtx, err := requestContext(ctx)
	if err != nil {
		return err
	}

	if err := c.client.Del(
		requestCtx,
		c.buildkey(key),
	).Err(); err != nil {
		return fmt.Errorf("impossible de supprimer le cache : %w", err)
	}

	return nil

}

// Vérification de l'existence des données.
func (c *Cache) Exists(ctx *gin.Context, key string) (bool, error) {

	if c == nil || c.client == nil {
		return false, fmt.Errorf("client Redis indisponible")
	}

	if key == "" {
		return false, fmt.Errorf("clé cache absente")
	}

	// Récupération du contexte HTTP.
	requestCtx, err := requestContext(ctx)
	if err != nil {
		return false, err
	}

	// Vérification de l'existence de la clé dans Redis.
	count, err := c.client.Exists(
		requestCtx,
		c.buildkey(key),
	).Result()

	if err != nil {
		return false, fmt.Errorf("impossible de vérifier le cache : %w", err)
	}

	return count > 0, nil

}

// Suppression des données d'une catégorie.
func (c *Cache) DeletePrefix(ctx *gin.Context, prefix string) error {

	if c == nil || c.client == nil {
		return fmt.Errorf("client Redis indisponible")
	}

	// Vérification de la présence du préfixe.
	if prefix == "" {
		return fmt.Errorf("préfixe absent")
	}

	// Récupération du contexte HTTP.
	requestCtx, err := requestContext(ctx)
	if err != nil {
		return err
	}

	pattern := c.buildkey(prefix) + "*"

	iter := c.client.Scan(
		requestCtx,
		0,
		pattern,
		100,
	).Iterator()

	for iter.Next(requestCtx) {

		if err := c.client.Del(
			requestCtx,
			iter.Val(),
		).Err(); err != nil {
			return fmt.Errorf("impossible de supprimer la clé %s : %w", iter.Val(), err)
		}
	}

	if err := iter.Err(); err != nil {
		return fmt.Errorf("erreur lors du parcours Redis : %w", err)
	}

	return nil

}
