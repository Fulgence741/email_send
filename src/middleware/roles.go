package middleware

import (
	setting "email-send-API/src/Setting"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	RoleUser      = setting.RoleUser
	RoleModerator = setting.RoleModerator

	PermissionEmailCreate = setting.PermissionEmailCreate
	PermissionEmailRead   = setting.PermissionEmailRead
	PermissionEmailDelete = setting.PermissionEmailDelete
	PermissionAttemptRead = setting.PermissionAttemptRead
)

// RequireAdmin réserve une route à l'administrateur configuré.
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !setting.IsAdmin(c) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "Cette action est réservée à l'administrateur.",
			})
			return
		}
		c.Next()
	}
}

// RequireRole autorise l'administrateur ou une application portant l'un des rôles indiqués.
func RequireRole(roles ...string) gin.HandlerFunc {
	allowedRoles := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowedRoles[role] = struct{}{}
	}

	return func(c *gin.Context) {
		if setting.IsAdmin(c) {
			c.Next()
			return
		}

		role, authenticated := setting.AuthenticatedApplicationRole(c)
		if !authenticated {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "Application non authentifiée.",
			})
			return
		}
		if _, allowed := allowedRoles[role]; !allowed {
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
		if setting.IsAdmin(c) {
			c.Next()
			return
		}
		if !setting.HasApplicationPermission(c, permission) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "Cette application ne possède pas la permission requise.",
			})
			return
		}
		c.Next()
	}
}
