package domain

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

const jwtSecret = "unit-test-secret"

func mintInput() MintInput {
	return MintInput{
		UserID: "u1", ProviderID: "p1", PartnerID: "pt1",
		Role: "provider_admin", SessionID: "s1",
	}
}

func TestMintTokenClaimsRoundTrip(t *testing.T) {
	svc := NewService(nil, jwtSecret, time.Hour)
	res, err := svc.MintToken(context.Background(), mintInput())
	if err != nil {
		t.Fatalf("MintToken: %v", err)
	}
	c, err := platform.ParseToken(jwtSecret, res.Token)
	if err != nil {
		t.Fatalf("ParseToken: %v", err)
	}
	if c.UserID != "u1" || c.ProviderID != "p1" || c.PartnerID != "pt1" ||
		c.Role != "provider_admin" || c.SessionID != "s1" {
		t.Fatalf("claims mismatch: %+v", c)
	}
	if !c.HasScope("users:write") {
		t.Fatal("minted token missing provider_admin scopes")
	}
}

func TestMintTokenRejectsUnknownRole(t *testing.T) {
	svc := NewService(nil, jwtSecret, time.Hour)
	in := mintInput()
	in.Role = "intruder"
	if _, err := svc.MintToken(context.Background(), in); !errors.Is(err, ErrUnknownRole) {
		t.Fatalf("expected ErrUnknownRole, got %v", err)
	}
}

func TestMintTokenRejectsEmptyIdentity(t *testing.T) {
	svc := NewService(nil, jwtSecret, time.Hour)
	in := mintInput()
	in.ProviderID = ""
	if _, err := svc.MintToken(context.Background(), in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}
