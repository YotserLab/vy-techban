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

// IAM-R11/IAM-R12: known roles mint signed tokens carrying identity and resolved scopes.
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

// IAM-R12: unknown roles are not mintable.
func TestMintTokenRejectsUnknownRole(t *testing.T) {
	svc := NewService(nil, jwtSecret, time.Hour)
	in := mintInput()
	in.Role = "intruder"
	if _, err := svc.MintToken(context.Background(), in); !errors.Is(err, ErrUnknownRole) {
		t.Fatalf("expected ErrUnknownRole, got %v", err)
	}
}

// IAM-R11: user, tenant and session identity are mandatory.
func TestMintTokenRejectsEmptyIdentity(t *testing.T) {
	svc := NewService(nil, jwtSecret, time.Hour)
	in := mintInput()
	in.ProviderID = ""
	if _, err := svc.MintToken(context.Background(), in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

type fakeGrantStore struct {
	grants map[string]bool
}

func (f *fakeGrantStore) Ping(context.Context) error { return nil }
func (f *fakeGrantStore) CreateGrant(_ context.Context, providerID, userID, accountID string) (*Grant, error) {
	key := providerID + ":" + userID + ":" + accountID
	f.grants[key] = true
	return &Grant{ID: "g1", ProviderID: providerID, UserID: userID, AccountID: accountID}, nil
}
func (f *fakeGrantStore) ListGrants(context.Context, string, string) ([]Grant, error) {
	return nil, nil
}
func (f *fakeGrantStore) RevokeGrant(context.Context, string, string) error { return nil }
func (f *fakeGrantStore) HasGrant(_ context.Context, providerID, userID, accountID string) (bool, error) {
	return f.grants[providerID+":"+userID+":"+accountID], nil
}

func TestAccountGrantsAreTenantScoped(t *testing.T) {
	store := &fakeGrantStore{grants: map[string]bool{}}
	svc := NewService(store, jwtSecret, time.Hour)
	ctx := context.Background()
	// IAM-R13: grant tuples are explicit and checks never cross tenant boundaries.
	if _, err := svc.CreateGrant(ctx, "p1", "u1", "acc1"); err != nil {
		t.Fatal(err)
	}
	ok, err := svc.CheckGrant(ctx, "p1", "u1", "acc1")
	if err != nil || !ok {
		t.Fatalf("same-tenant grant check ok=%v err=%v", ok, err)
	}
	ok, err = svc.CheckGrant(ctx, "p2", "u1", "acc1")
	if err != nil || ok {
		t.Fatalf("cross-tenant grant check ok=%v err=%v", ok, err)
	}
	if _, err := svc.CreateGrant(ctx, "", "u1", "acc1"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty tenant grant: %v", err)
	}
}
