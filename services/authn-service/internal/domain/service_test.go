package domain

import (
	"context"
	"errors"
	"testing"
	"time"
)

// ---- fakes for the driven ports ----

type fakeStore struct {
	user        *User
	mfaSecret   string
	mfaEnabled  bool
	mfaErr      error
	sessions    []string
	users       []User
	lastSession string
}

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) CreateUser(_ context.Context, u *User) error {
	f.users = append(f.users, *u)
	return nil
}

func (f *fakeStore) GetUserByEmail(_ context.Context, providerID, email string) (*User, error) {
	if f.user == nil || f.user.ProviderID != providerID || f.user.Email != email {
		return nil, ErrNotFound
	}
	return f.user, nil
}

func (f *fakeStore) GetUser(_ context.Context, id string) (*User, error) {
	if f.user == nil || f.user.ID != id {
		return nil, ErrNotFound
	}
	return f.user, nil
}

func (f *fakeStore) ListUsers(context.Context, string, string) ([]User, error) {
	return f.users, nil
}

func (f *fakeStore) SetUserStatus(context.Context, string, string, string) error { return nil }

func (f *fakeStore) CreateSession(_ context.Context, userID, token string, _ time.Time) error {
	f.sessions = append(f.sessions, token)
	f.lastSession = token
	return nil
}

func (f *fakeStore) GetSessionUser(context.Context, string) (*User, error) { return nil, ErrNotFound }
func (f *fakeStore) DeleteSession(context.Context, string) error           { return nil }
func (f *fakeStore) DeleteSessionsByUser(context.Context, string, string) error {
	return nil
}

func (f *fakeStore) GetMFA(context.Context, string) (string, bool, error) {
	return f.mfaSecret, f.mfaEnabled, f.mfaErr
}
func (f *fakeStore) SetMFA(context.Context, string, string, bool) error { return nil }

func (f *fakeStore) CreateInvite(context.Context, *Invite) error { return nil }
func (f *fakeStore) PendingInvite(context.Context, string, string) (*Invite, error) {
	return nil, ErrNotFound
}
func (f *fakeStore) ListInvites(context.Context, string) ([]Invite, error) { return nil, nil }
func (f *fakeStore) RevokeInvite(context.Context, string, string) error    { return nil }
func (f *fakeStore) AcceptInviteTx(context.Context, string, *User) error   { return nil }
func (f *fakeStore) ExpireInvite(context.Context, string) error            { return nil }
func (f *fakeStore) GetInviteByToken(context.Context, string) (*Invite, error) {
	return nil, ErrNotFound
}

type fakeProviders struct{ providerID string }

func (f fakeProviders) ResolveSlug(_ context.Context, slug string) (string, error) {
	if slug != "techban" {
		return "", errors.New("unknown slug")
	}
	return f.providerID, nil
}

type fakeMinter struct{ last MintRequest }

func (f *fakeMinter) Mint(_ context.Context, req MintRequest) (string, error) {
	f.last = req
	return "signed.jwt.token", nil
}

// ---- tests ----

func seedService(t *testing.T, status string) (*Service, *fakeStore, *fakeMinter) {
	t.Helper()
	hash, err := HashPassword("S3cret!pass")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	store := &fakeStore{user: &User{
		ID: "u1", ProviderID: "p1", Email: "a@b.c", Name: "A",
		PasswordHash: hash, Role: "provider_admin", Status: status,
	}}
	minter := &fakeMinter{}
	return NewService(store, fakeProviders{providerID: "p1"}, minter), store, minter
}

func TestLoginSuccess(t *testing.T) {
	svc, store, minter := seedService(t, "active")
	res, err := svc.Login(context.Background(), "techban", "a@b.c", "S3cret!pass", "")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if res.Token != "signed.jwt.token" || res.MFARequired || res.User == nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(store.sessions) != 1 {
		t.Fatal("session not persisted")
	}
	if minter.last.SessionID == "" || minter.last.ProviderID != "p1" {
		t.Fatalf("mint request missing identity: %+v", minter.last)
	}
}

func TestLoginWrongPasswordFailsClosed(t *testing.T) {
	svc, _, _ := seedService(t, "active")
	if _, err := svc.Login(context.Background(), "techban", "a@b.c", "bad", ""); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}

func TestLoginUnknownSlugFailsClosed(t *testing.T) {
	svc, _, _ := seedService(t, "active")
	if _, err := svc.Login(context.Background(), "other", "a@b.c", "S3cret!pass", ""); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}

func TestLoginBlockedUser(t *testing.T) {
	svc, _, _ := seedService(t, "blocked")
	if _, err := svc.Login(context.Background(), "techban", "a@b.c", "S3cret!pass", ""); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}

func TestLoginMFAChallengeThenSuccess(t *testing.T) {
	svc, store, _ := seedService(t, "active")
	secret, err := GenerateMFASecret()
	if err != nil {
		t.Fatalf("secret: %v", err)
	}
	store.mfaSecret, store.mfaEnabled = secret, true

	res, err := svc.Login(context.Background(), "techban", "a@b.c", "S3cret!pass", "")
	if err != nil || !res.MFARequired {
		t.Fatalf("expected MFA challenge, got res=%+v err=%v", res, err)
	}
	if _, err := svc.Login(context.Background(), "techban", "a@b.c", "S3cret!pass", "000000"); !errors.Is(err, ErrInvalidTOTP) {
		t.Fatalf("expected ErrInvalidTOTP, got %v", err)
	}
	code, err := TOTPCode(secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("code: %v", err)
	}
	res, err = svc.Login(context.Background(), "techban", "a@b.c", "S3cret!pass", code)
	if err != nil || res.Token == "" {
		t.Fatalf("MFA login failed: res=%+v err=%v", res, err)
	}
}

func TestCreateUserRoleGuard(t *testing.T) {
	svc, _, _ := seedService(t, "active")
	_, err := svc.CreateUser(context.Background(), "provider_admin", "p1", "", "x@y.z", "X", "pw", "system_admin")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-system_admin creating system_admin: got %v", err)
	}
	u, err := svc.CreateUser(context.Background(), "system_admin", "p1", "", "x@y.z", "X", "pw", "system_admin")
	if err != nil || u.Role != "system_admin" {
		t.Fatalf("system_admin creation failed: %v", err)
	}
}
