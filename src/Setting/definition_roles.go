package setting

// Définition des rôles et permissions pour l'API.
const (
	RoleAdmin     = "ADMIN"
	RoleUser      = "USER"
	RoleModerator = "MODERATOR"

	// Permissions pour les actions sur les emails et les tentatives d'envoi
	PermissionEmailCreate = "email:create"
	PermissionEmailRead   = "email:read"
	PermissionEmailDelete = "email:delete"
	PermissionAttemptRead = "attempts:read"
)

// PermissionsForRole returns the fixed permissions assigned to an application role.
func PermissionsForRole(role string) []string {
	switch role { // Retourne les permissions en fonction du rôle
	case RoleUser: // Rôle d'utilisateur standard
		return []string{
			PermissionEmailCreate, // Permission de créer un email
			PermissionEmailRead,   // Permission de lire un email
			PermissionEmailDelete, // Permission de supprimer un email
			PermissionAttemptRead, // Permission de lire les tentatives d'envoi d'email
		}
		// Rôle de modérateur
	case RoleModerator: // Retourne les permissions pour le rôle de modérateur
		return []string{ // Permissions pour le rôle de modérateur
			PermissionEmailRead,   // Permission de lire un email
			PermissionAttemptRead, // Permission de lire les tentatives d'envoi d'email
		}
		// Rôle d'administrateur
	case RoleAdmin: // Retourne les permissions pour le rôle d'administrateur
		return []string{ // Permissions pour le rôle d'administrateur
			PermissionEmailCreate, // Permission de créer un email
			PermissionEmailRead,   // Permission de lire un email
			PermissionEmailDelete, // Permission de supprimer un email
			PermissionAttemptRead, // Permission de lire les tentatives d'envoi d'email
		}
	default: // Si le rôle n'est pas reconnu, retourne nil
		return nil
	}
}
