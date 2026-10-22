// Package domain holds the gateway's routing policy: which URL prefixes
// map to which upstream service, and which paths are reachable without
// a JWT. Pure data + functions — no I/O.
package domain

import "strings"

// Route maps a path prefix to an upstream key resolved via environment.
type Route struct {
	Prefix   string
	Upstream string
}

// Routes is the edge routing table. Longest prefix wins. Extend as new
// services come online (wallet, charge, link...).
func Routes() []Route {
	return []Route{
		{Prefix: "/api/v1/users/invites", Upstream: "authn"},
		{Prefix: "/api/v1/users", Upstream: "authn"},
		{Prefix: "/api/v1/auth", Upstream: "authn"},
		{Prefix: "/api/v1/invites", Upstream: "authn"},
		{Prefix: "/api/v1/grants", Upstream: "authz"},
		{Prefix: "/api/v1/scopes", Upstream: "authz"},
		{Prefix: "/api/v1/providers", Upstream: "provider"},
		{Prefix: "/api/v1/partners", Upstream: "provider"},
		{Prefix: "/api/v1/persons", Upstream: "person"},
		{Prefix: "/api/v1/representatives", Upstream: "commercial"},
		{Prefix: "/api/v1/proposals", Upstream: "commercial"},
		{Prefix: "/api/v1/tariffs", Upstream: "commercial"},
		{Prefix: "/api/v1/crm", Upstream: "commercial"},
		{Prefix: "/api/v1/assets", Upstream: "equipment"},
		{Prefix: "/api/v1/terminals", Upstream: "equipment"},
		{Prefix: "/api/v1/settings", Upstream: "whitelabel"},
		{Prefix: "/api/v1/refs", Upstream: "whitelabel"},
		{Prefix: "/api/v1/maintenance", Upstream: "whitelabel"},
		{Prefix: "/api/v1/notifications", Upstream: "notification"},
		{Prefix: "/api/v1/wallet", Upstream: "wallet"},
		{Prefix: "/api/v1/scheduled-payments", Upstream: "wallet"},
		{Prefix: "/api/v1/payments", Upstream: "charge"},
		{Prefix: "/api/v1/captures", Upstream: "charge"},
		{Prefix: "/api/v1/recurring-debits", Upstream: "debit"},
		{Prefix: "/api/v1/payment-links", Upstream: "link"},
		{Prefix: "/api/v1/pay/", Upstream: "link"},
		{Prefix: "/api/v1/vault", Upstream: "vault"},
		{Prefix: "/api/v1/receivables", Upstream: "settlement"},
		{Prefix: "/api/v1/settlements", Upstream: "settlement"},
		{Prefix: "/api/v1/anticipations", Upstream: "settlement"},
		{Prefix: "/api/v1/reconciliation", Upstream: "settlement"},
		{Prefix: "/api/v1/points", Upstream: "benefits"},
		{Prefix: "/api/v1/plans", Upstream: "benefits"},
		{Prefix: "/api/v1/marketplace", Upstream: "benefits"},
		{Prefix: "/api/v1/products", Upstream: "products"},
		{Prefix: "/api/v1/audit", Upstream: "audit"},
	}
}

// RouteFor resolves the upstream for a request path (longest match).
func RouteFor(path string) (Route, bool) {
	var best Route
	found := false
	for _, r := range Routes() {
		if strings.HasPrefix(path, r.Prefix) && len(r.Prefix) > len(best.Prefix) {
			best, found = r, true
		}
	}
	return best, found
}

// PublicAllowed reports whether (method, path) is reachable without a
// JWT. Keep this list minimal: login, invite resolution/acceptance, and
// the aggregate platform status.
func PublicAllowed(method, path string) bool {
	switch {
	case method == "POST" && path == "/api/v1/auth/login":
		return true
	case method == "GET" && strings.HasPrefix(path, "/api/v1/invites/") &&
		strings.HasSuffix(path, "/resolve"):
		return true
	case method == "POST" && path == "/api/v1/invites/accept":
		return true
	case method == "GET" && path == "/api/v1/platform/status":
		return true
	case (method == "POST" || method == "GET") && strings.HasPrefix(path, "/api/v1/pay/"):
		return true // public link checkout: the token is the credential
	}
	return false
}
