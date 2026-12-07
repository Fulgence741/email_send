package middleware

import (
	setting "email-send-API/src/Setting"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Définition des rôles et permissions pour l'API.
const (
	RoleUser      = setting.RoleUser      // Rôle d'utilisateur standard
	RoleModerator = setting.RoleModerator // Rôle de modérateur

	PermissionEmailCreate = setting.PermissionEmailCreate // Permission de créer un email
	PermissionEmailRead   = setting.PermissionEmailRead   // Permission de lire un email
	PermissionEmailDelete = setting.PermissionEmailDelete // Permission de supprimer un email
	PermissionAttemptRead = setting.PermissionAttemptRead // Permission de lire les tentatives d'envoi d'email
)

// RequireAdmin réserve une route à l'administrateur configuré.
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Vérifie si l'utilisateur est l'administrateur
		if !setting.IsAdmin(c) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "Vous ne pouvez effectuer cette action.",
			})
			return
		}
		c.Next()
	}
}

// RequireRole autorise l'administrateur ou une application portant l'un des rôles indiqués.
func RequireRole(roles ...string) gin.HandlerFunc {
	// Crée un ensemble de rôles autorisés pour une vérification rapide
	allowedRoles := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowedRoles[role] = struct{}{}
	}

	// Retourne un middleware qui vérifie le rôle de l'application authentifiée
	return func(c *gin.Context) {
		if setting.IsAdmin(c) {
			c.Next()
			return
		}

		// Vérifie le rôle de l'application authentifiée
		role, authenticated := setting.AuthenticatedApplicationRole(c)
		if !authenticated {
			// L'application n'est pas authentifiée, renvoie une réponse 401 Unauthorized
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "Application non authentifiée.",
			})
			return
		}
		// Vérifie si le rôle de l'application est autorisé
		if _, allowed := allowedRoles[role]; !allowed {
			// Le rôle de l'application n'est pas autorisé, renvoie une réponse 403 Forbidden
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "Le rôle de cette application n'autorise pas cette action.",
			})
			return
		}
		c.Next()
	}
}

// RequirePermission vérifie la permission attribuée à l'application authentifiée.
func RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Vérifie si l'utilisateur est l'administrateur
		if setting.IsAdmin(c) {
			c.Next()
			return
		}
		// Vérifie si l'application authentifiée possède la permission requise
		if !setting.HasApplicationPermission(c, permission) {

			// L'application authentifiée ne possède pas la permission requise, renvoie une réponse 403 Forbidden
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "Cette application ne possède pas la permission requise.",
			})
			return
		}
		c.Next()
	}
}
