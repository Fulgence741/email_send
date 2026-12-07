package setting

const (
	RoleAdmin     = "ADMIN"
	RoleUser      = "USER"
	RoleModerator = "MODERATOR"

	PermissionEmailCreate = "email:create"
	PermissionEmailRead   = "email:read"
	PermissionEmailDelete = "email:delete"
	PermissionAttemptRead = "attempts:read"
)

// PermissionsForRole returns the fixed permissions assigned to an application role.
func PermissionsForRole(role string) []string {
	switch role {
	case RoleUser:
		return []string{
			PermissionEmailCreate,
			PermissionEmailRead,
			PermissionEmailDelete,
			PermissionAttemptRead,
		}
	case RoleModerator:
		return []string{
			PermissionEmailRead,
			PermissionAttemptRead,
		}
	default:
		return nil
	}
}
