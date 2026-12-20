package domain

import (
	"context"
	"errors"
	"testing"
	"time"
)

// ---- fakes for the driven ports ----

type fakeStore struct {
	user          *User
	mfaSecret     string
	mfaEnabled    bool
	mfaErr        error
	sessions      []string
	users         []User
	lastSession   string
	deletedToken  string
	revokedUser   string
	statusUpdates []string
	invites       map[string]*Invite
}

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) CreateUser(_ context.Context, u *User) error {
	f.users = append(f.users, *u)
	return nil
}

func (f *fakeStore) GetUserByEmail(_ context.Context, providerID, email string) (*User, error) {
	if f.user != nil && f.user.ProviderID == providerID && f.user.Email == email {
		return f.user, nil
	}
	for i := range f.users {
		if f.users[i].ProviderID == providerID && f.users[i].Email == email {
			return &f.users[i], nil
		}
	}
	return nil, ErrNotFound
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

func (f *fakeStore) SetUserStatus(_ context.Context, _, id, status string) error {
	f.statusUpdates = append(f.statusUpdates, id+":"+status)
	return nil
}

func (f *fakeStore) CreateSession(_ context.Context, userID, token string, _ time.Time) error {
	f.sessions = append(f.sessions, token)
	f.lastSession = token
	return nil
}

func (f *fakeStore) GetSessionUser(context.Context, string) (*User, error) { return nil, ErrNotFound }
func (f *fakeStore) DeleteSession(_ context.Context, token string) error {
	f.deletedToken = token
	return nil
}
func (f *fakeStore) DeleteSessionsByUser(_ context.Context, _, userID string) error {
	f.revokedUser = userID
	return nil
}

func (f *fakeStore) GetMFA(context.Context, string) (string, bool, error) {
	return f.mfaSecret, f.mfaEnabled, f.mfaErr
}
func (f *fakeStore) SetMFA(context.Context, string, string, bool) error { return nil }

func (f *fakeStore) CreateInvite(_ context.Context, in *Invite) error {
	if f.invites == nil {
		f.invites = map[string]*Invite{}
	}
	cp := *in
	f.invites[in.Token] = &cp
	return nil
}
func (f *fakeStore) PendingInvite(_ context.Context, providerID, email string) (*Invite, error) {
	for _, in := range f.invites {
		if in.ProviderID == providerID && in.Email == email && in.Status == "pending" {
			return in, nil
		}
	}
	return nil, ErrNotFound
}
func (f *fakeStore) ListInvites(context.Context, string) ([]Invite, error) { return nil, nil }
func (f *fakeStore) RevokeInvite(context.Context, string, string) error    { return nil }
func (f *fakeStore) AcceptInviteTx(_ context.Context, inviteID string, u *User) error {
	for _, in := range f.invites {
		if in.ID == inviteID && in.Status == "pending" {
			in.Status = "accepted"
			in.AcceptedAt = nowRFC3339()
			f.users = append(f.users, *u)
			return nil
		}
	}
	return ErrInviteInvalid
}
func (f *fakeStore) ExpireInvite(_ context.Context, id string) error {
	for _, in := range f.invites {
		if in.ID == id {
			in.Status = "expired"
		}
	}
	return nil
}
func (f *fakeStore) GetInviteByToken(_ context.Context, token string) (*Invite, error) {
	if in, ok := f.invites[token]; ok {
		return in, nil
	}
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
	store := &fakeStore{invites: map[string]*Invite{}, user: &User{
		ID: "u1", ProviderID: "p1", Email: "a@b.c", Name: "A",
		PasswordHash: hash, Role: "provider_admin", Status: status,
	}}
	minter := &fakeMinter{}
	return NewService(store, fakeProviders{providerID: "p1"}, minter), store, minter
}

// IAM-R01/IAM-R02: valid active credentials create a session and mint tenant-scoped identity.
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

// IAM-R01: wrong credentials fail closed as unauthorized.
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

// IAM-R03/IAM-R04: MFA challenge precedes session creation and TOTP uses the compatible window.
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

// IAM-R06: only system_admin actors may create another system_admin.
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

func TestSessionAndUserStatusRevocation(t *testing.T) {
	svc, store, _ := seedService(t, "active")
	ctx := context.Background()
	// IAM-R05: logout deletes only the presented session and user revocation deletes that user's sessions.
	if err := svc.Logout(ctx, "session-1"); err != nil {
		t.Fatal(err)
	}
	if store.deletedToken != "session-1" {
		t.Fatalf("deleted token=%q", store.deletedToken)
	}
	if err := svc.RevokeUserSessions(ctx, "p1", "u1"); err != nil {
		t.Fatal(err)
	}
	if store.revokedUser != "u1" {
		t.Fatalf("revoked user=%q", store.revokedUser)
	}
	// IAM-R07: user status is constrained to active/blocked.
	if err := svc.SetUserStatus(ctx, "p1", "u1", "blocked"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetUserStatus(ctx, "p1", "u1", "deleted"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad user status: %v", err)
	}
}

func TestInviteLifecycle(t *testing.T) {
	svc, store, _ := seedService(t, "active")
	ctx := context.Background()
	// IAM-R08: existing users and pending invites conflict; a new invite is random, pending and expiring.
	if _, err := svc.CreateInvite(ctx, "p1", "a@b.c", "viewer", "admin"); !errors.Is(err, ErrConflict) {
		t.Fatalf("invite for existing user: %v", err)
	}
	in, err := svc.CreateInvite(ctx, "p1", "new@b.c", "viewer", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if in.Status != "pending" || len(in.Token) != 64 || in.ExpiresAt == "" {
		t.Fatalf("unexpected invite: %+v", in)
	}
	if _, err := svc.CreateInvite(ctx, "p1", "new@b.c", "viewer", "admin"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate pending invite: %v", err)
	}

	// IAM-R09/IAM-R10: a pending unexpired invite is usable once and atomically creates an active bcrypt user.
	if _, err := svc.ResolveInvite(ctx, in.Token); err != nil {
		t.Fatal(err)
	}
	u, err := svc.AcceptInvite(ctx, in.Token, "New User", "pw")
	if err != nil {
		t.Fatal(err)
	}
	if u.Status != "active" || u.PasswordHash == "pw" || !CheckPassword(u.PasswordHash, "pw") {
		t.Fatalf("unexpected accepted user: %+v", u)
	}
	if store.invites[in.Token].Status != "accepted" {
		t.Fatalf("invite not consumed: %+v", store.invites[in.Token])
	}
	if _, err := svc.AcceptInvite(ctx, in.Token, "Again", "pw"); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("invite replay: %v", err)
	}
}

func TestExpiredInviteIsLazilyExpired(t *testing.T) {
	svc, store, _ := seedService(t, "active")
	ctx := context.Background()
	in, err := svc.CreateInvite(ctx, "p1", "old@b.c", "viewer", "admin")
	if err != nil {
		t.Fatal(err)
	}
	// IAM-R09: expired pending invites are marked expired on first use.
	store.invites[in.Token].ExpiresAt = time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	if _, err := svc.ResolveInvite(ctx, in.Token); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("expired resolve: %v", err)
	}
	if store.invites[in.Token].Status != "expired" {
		t.Fatalf("status=%q", store.invites[in.Token].Status)
	}
}
