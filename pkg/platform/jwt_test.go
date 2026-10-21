package platform

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testSecret = "unit-test-secret"

func testClaims() Claims {
	return Claims{
		UserID: "u1", ProviderID: "p1", PartnerID: "pt1",
		Role: "provider_admin", SessionID: "s1",
		Scopes: []string{"users:read", "users:write"},
	}
}

func TestMintParseRoundTrip(t *testing.T) {
	token, err := MintToken(testSecret, testClaims(), time.Hour)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	c, err := ParseToken(testSecret, token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := testClaims()
	if c.UserID != want.UserID || c.ProviderID != want.ProviderID ||
		c.PartnerID != want.PartnerID || c.Role != want.Role ||
		c.SessionID != want.SessionID {
		t.Fatalf("claims mismatch: %+v", c)
	}
	if len(c.Scopes) != 2 || c.Scopes[0] != "users:read" {
		t.Fatalf("scopes mismatch: %v", c.Scopes)
	}
}

func TestParseTokenRejectsWrongSecret(t *testing.T) {
	token, err := MintToken(testSecret, testClaims(), time.Hour)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	if _, err := ParseToken("other-secret", token); err == nil {
		t.Fatal("expected signature error")
	}
}

func TestParseTokenRejectsExpired(t *testing.T) {
	token, err := MintToken(testSecret, testClaims(), -time.Hour)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	if _, err := ParseToken(testSecret, token); err == nil {
		t.Fatal("expected expiry error")
	}
}

func TestHasScopeWildcardAndExact(t *testing.T) {
	c := testClaims()
	if !c.HasScope("users:read") || c.HasScope("wallet:write") {
		t.Fatal("exact scope check failed")
	}
	wild := Claims{Scopes: []string{"*"}}
	if !wild.HasScope("anything:at:all") {
		t.Fatal("wildcard should grant every scope")
	}
}

func TestRequireAuthRejectsMissingToken(t *testing.T) {
	called := false
	h := RequireAuth(testSecret, func(w http.ResponseWriter, r *http.Request) { called = true })
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if called || rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d called=%v", rec.Code, called)
	}
}

func TestRequireScopeForbidden(t *testing.T) {
	token, _ := MintToken(testSecret, testClaims(), time.Hour)
	h := RequireScope(testSecret, "admin:only", func(w http.ResponseWriter, r *http.Request) {})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
