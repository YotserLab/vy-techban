package domain

import "testing"

// EDG-R01: longest-prefix routing sends each API family to its owning upstream.
func TestRouteForLongestPrefix(t *testing.T) {
	cases := []struct {
		path     string
		upstream string
	}{
		{"/api/v1/auth/login", "authn"},
		{"/api/v1/users", "authn"},
		{"/api/v1/users/invites", "authn"},
		{"/api/v1/grants", "authz"},
		{"/api/v1/scopes", "authz"},
		{"/api/v1/providers", "provider"},
		{"/api/v1/partners/x/status", "provider"},
	}
	for _, c := range cases {
		r, ok := RouteFor(c.path)
		if !ok || r.Upstream != c.upstream {
			t.Errorf("RouteFor(%q) = %+v ok=%v, want upstream %q", c.path, r, ok, c.upstream)
		}
	}
}

func TestRouteForUnknownPath(t *testing.T) {
	if _, ok := RouteFor("/api/v1/not-a-real-prefix"); ok {
		t.Error("unrouted prefix should not match")
	}
	if _, ok := RouteFor("/other"); ok {
		t.Error("unknown path should not match")
	}
}

// EDG-R03: only the explicit public credential endpoints bypass JWT authentication.
func TestPublicAllowed(t *testing.T) {
	ok := []struct{ method, path string }{
		{"POST", "/api/v1/auth/login"},
		{"GET", "/api/v1/invites/abc123/resolve"},
		{"POST", "/api/v1/invites/accept"},
		{"GET", "/api/v1/platform/status"},
	}
	for _, c := range ok {
		if !PublicAllowed(c.method, c.path) {
			t.Errorf("PublicAllowed(%s %s) = false, want true", c.method, c.path)
		}
	}
	denied := []struct{ method, path string }{
		{"GET", "/api/v1/auth/login"},         // wrong method
		{"POST", "/api/v1/invites/x/resolve"}, // wrong method on public path
		{"GET", "/api/v1/users"},
		{"DELETE", "/api/v1/users/1"},
		{"GET", "/api/v1/providers"},
	}
	for _, c := range denied {
		if PublicAllowed(c.method, c.path) {
			t.Errorf("PublicAllowed(%s %s) = true, want false", c.method, c.path)
		}
	}
}
