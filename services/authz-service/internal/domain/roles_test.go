package domain

import "testing"

// IAM-R12: the role catalog grants wildcard only to system_admin.
func TestScopesSystemAdminWildcard(t *testing.T) {
	s := Scopes("system_admin")
	if len(s) != 1 || s[0] != "*" {
		t.Fatalf("system_admin scopes = %v, want [*]", s)
	}
}

func TestScopesProviderAdmin(t *testing.T) {
	s := Scopes("provider_admin")
	for _, want := range []string{"users:write", "commercial:approve", "audit:read"} {
		if !contains(s, want) {
			t.Errorf("provider_admin missing scope %q", want)
		}
	}
	if contains(s, "*") {
		t.Error("provider_admin must not be wildcard")
	}
}

// IAM-R12: partner and viewer roles are least-privilege; unknown roles are not mintable by the service.
func TestScopesLeastPrivilege(t *testing.T) {
	if got := Scopes("partner_user"); len(got) != 1 || got[0] != "portal:read" {
		t.Fatalf("partner_user scopes = %v", got)
	}
	if got := Scopes("viewer"); len(got) != 1 || got[0] != "directory:read" {
		t.Fatalf("viewer scopes = %v", got)
	}
	// Unknown roles degrade to viewer, matching monolith default.
	if got := Scopes("bogus"); len(got) != 1 || got[0] != "directory:read" {
		t.Fatalf("default scopes = %v", got)
	}
}

func TestKnownRole(t *testing.T) {
	for _, r := range []string{"system_admin", "provider_admin", "operator", "viewer", "partner_user"} {
		if !KnownRole(r) {
			t.Errorf("role %q should be known", r)
		}
	}
	if KnownRole("superuser") {
		t.Error("unknown role reported as known")
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
