package domain

// IAM-R12: the role catalog maps each known role to its exact scopes.
// Ported from the monolith (internal/store Scopes) — the source of truth
// for the role catalogue remains there until this service ships.
func Scopes(role string) []string {
	switch role {
	case "system_admin":
		return []string{"*"}
	case "provider_admin":
		return []string{
			"directory:read", "directory:write",
			"partners:read", "partners:write",
			"users:read", "users:write",
			"audit:read",
			"settings:read", "settings:write",
			"commercial:read", "commercial:write", "commercial:approve",
			"assets:read", "assets:write",
			"notifications:read", "notifications:write",
			"payments:read", "payments:write",
			"wallet:read", "wallet:write",
			"points:read", "points:write",
			"integrations:read", "integrations:write",
			"backoffice:read",
			"portal:read",
			"support:read", "support:write",
			"catalog:read", "catalog:write",
		}
	case "operator":
		return []string{
			"directory:read", "directory:write",
			"partners:read",
			"commercial:read", "commercial:write",
			"assets:read", "assets:write",
			"payments:read", "payments:write",
			"wallet:read",
			"points:read",
			"backoffice:read",
			"portal:read",
			"support:read", "support:write",
			"catalog:read",
		}
	case "partner_user":
		return []string{"portal:read"}
	default: // viewer
		return []string{"directory:read"}
	}
}

// KnownRole reports whether role is a recognised catalogue role.
func KnownRole(role string) bool {
	switch role {
	case "system_admin", "provider_admin", "operator", "viewer", "partner_user":
		return true
	}
	return false
}
