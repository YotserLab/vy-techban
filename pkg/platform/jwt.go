package platform

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims is the identity contract minted by authz-service and validated
// locally by every service. Obtaining one requires a successful login;
// clients cannot forge identity headers.
type Claims struct {
	UserID     string
	ProviderID string
	PartnerID  string
	Role       string
	SessionID  string
	Scopes     []string
}

type jwtClaims struct {
	ProviderID string   `json:"prv"`
	PartnerID  string   `json:"prt,omitempty"`
	Role       string   `json:"role"`
	SessionID  string   `json:"sid"`
	Scopes     []string `json:"scp"`
	jwt.RegisteredClaims
}

// MintToken signs an HS256 access token for the given identity.
// Called by authz-service only.
func MintToken(secret string, c Claims, ttl time.Duration) (string, error) {
	now := time.Now().UTC()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwtClaims{
		ProviderID: c.ProviderID,
		PartnerID:  c.PartnerID,
		Role:       c.Role,
		SessionID:  c.SessionID,
		Scopes:     c.Scopes,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "authz-service",
			Subject:   c.UserID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}).SignedString([]byte(secret))
}

// ParseToken validates signature and expiry, returning the identity claims.
func ParseToken(secret, token string) (*Claims, error) {
	var c jwtClaims
	_, err := jwt.ParseWithClaims(token, &c, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	return &Claims{
		UserID:     c.Subject,
		ProviderID: c.ProviderID,
		PartnerID:  c.PartnerID,
		Role:       c.Role,
		SessionID:  c.SessionID,
		Scopes:     c.Scopes,
	}, nil
}

// HasScope reports whether the claims grant the required scope.
func (c *Claims) HasScope(scope string) bool {
	for _, s := range c.Scopes {
		if s == "*" || s == scope {
			return true
		}
	}
	return false
}

type ctxKey string

const ctxClaims ctxKey = "platform.claims"

// ClaimsFrom extracts claims injected by RequireAuth/RequireScope.
func ClaimsFrom(r *http.Request) *Claims {
	c, _ := r.Context().Value(ctxClaims).(*Claims)
	return c
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}

// RequireAuth validates the Bearer JWT and injects Claims into the context.
func RequireAuth(secret string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, err := ParseToken(secret, bearerToken(r))
		if err != nil {
			RespondError(w, http.StatusUnauthorized, "missing or invalid token")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxClaims, claims)))
	}
}

// RequireScope wraps RequireAuth and additionally demands a scope.
func RequireScope(secret, scope string, next http.HandlerFunc) http.HandlerFunc {
	return RequireAuth(secret, func(w http.ResponseWriter, r *http.Request) {
		c := ClaimsFrom(r)
		if c == nil || !c.HasScope(scope) {
			RespondError(w, http.StatusForbidden, "insufficient permissions")
			return
		}
		next(w, r)
	})
}
