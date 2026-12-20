package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	tokens  map[string]*CardToken
	byToken map[string]*CardToken
}

func newFakeStore() *fakeStore {
	return &fakeStore{tokens: map[string]*CardToken{}, byToken: map[string]*CardToken{}}
}

func (f *fakeStore) Ping(ctx context.Context) error                                { return nil }
func (f *fakeStore) ListTokens(ctx context.Context, p string) ([]CardToken, error) { return nil, nil }
func (f *fakeStore) CreateToken(ctx context.Context, t *CardToken) error {
	f.tokens[t.ID] = t
	f.byToken[t.Token] = t
	return nil
}
func (f *fakeStore) ResolveToken(ctx context.Context, token string) (*CardToken, error) {
	if t, ok := f.byToken[token]; ok {
		return t, nil
	}
	return nil, ErrNotFound
}
func (f *fakeStore) RevokeToken(ctx context.Context, p, id string) error {
	if t, ok := f.tokens[id]; ok {
		t.Status = "revoked"
		return nil
	}
	return ErrNotFound
}

// PAY-R11, PAY-R12, PAY-R14
func TestTokenize(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	// 4111 1111 1111 1111 — canonical Luhn-valid test PAN
	tok, err := svc.Tokenize(ctx, "prov", "", "", "4111 1111 1111 1111", 12, 2030)
	if err != nil {
		t.Fatal(err)
	}
	if tok.Brand != "visa" || tok.Last4 != "1111" {
		t.Errorf("token = %+v", tok)
	}
	if len(tok.Token) < 8 {
		t.Error("token not generated")
	}
	// invalid PAN: bad Luhn
	if _, err := svc.Tokenize(ctx, "prov", "", "", "4111111111111112", 0, 0); !errors.Is(err, ErrInvalidInput) {
		t.Error("bad Luhn accepted")
	}
	// too short
	if _, err := svc.Tokenize(ctx, "prov", "", "", "41111", 0, 0); !errors.Is(err, ErrInvalidInput) {
		t.Error("short PAN accepted")
	}
	// non-digits only
	if _, err := svc.Tokenize(ctx, "prov", "", "", "abcd", 0, 0); !errors.Is(err, ErrInvalidInput) {
		t.Error("non-PAN accepted")
	}
	// bad exp month
	if _, err := svc.Tokenize(ctx, "prov", "", "", "4111111111111111", 13, 2030); !errors.Is(err, ErrInvalidInput) {
		t.Error("month 13 accepted")
	}
}

// PAY-R14
func TestBrandDetection(t *testing.T) {
	cases := map[string]string{
		"4111111111111111": "visa",
		"341111111111111":  "amex",
		"5500005555555559": "mastercard",
		"6011000990139424": "discover",
	}
	for pan, brand := range cases {
		if got := detectBrand(onlyDigits(pan)); got != brand {
			t.Errorf("brand(%s) = %q, want %q", pan, got, brand)
		}
	}
}

// PAY-R13
func TestResolveTokenOnlyActive(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store)
	ctx := context.Background()
	tok, err := svc.Tokenize(ctx, "prov", "", "", "4111111111111111", 12, 2030)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.ResolveToken(ctx, tok.Token); err != nil || got.ID != tok.ID {
		t.Fatalf("resolve active: %+v %v", got, err)
	}
	if err := svc.RevokeToken(ctx, "prov", tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolveToken(ctx, tok.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("resolve revoked: err = %v, want ErrNotFound", err)
	}
}
