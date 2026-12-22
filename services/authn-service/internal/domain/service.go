package domain

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrConflict        = errors.New("conflict")
	ErrInvalidInput    = errors.New("invalid input")
	ErrUnauthorized    = errors.New("invalid credentials")
	ErrInvalidTOTP     = errors.New("invalid mfa code")
	ErrForbidden       = errors.New("forbidden")
	ErrInviteInvalid   = errors.New("invite not usable")
	ErrTooManyAttempts = errors.New("too many attempts")
)

const (
	sessionTTL = 12 * time.Hour
	inviteTTL  = 7 * 24 * time.Hour
)

// User is an identity inside a provider tenant. PartnerID is empty for
// backoffice users, set for partner-scoped users.
type User struct {
	ID           string `json:"id"`
	ProviderID   string `json:"providerId"`
	PartnerID    string `json:"partnerId,omitempty"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
}

// Session is a server-side record backing a minted access token; deleting
// it revokes the session (introspection then fails).
type Session struct {
	Token     string `json:"-"`
	UserID    string `json:"userId"`
	ExpiresAt string `json:"expiresAt"`
	CreatedAt string `json:"createdAt"`
}

// Invite is a single-use onboarding link.
type Invite struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	Token      string `json:"token"`
	Status     string `json:"status"`
	ExpiresAt  string `json:"expiresAt"`
	AcceptedAt string `json:"acceptedAt,omitempty"`
	CreatedBy  string `json:"createdBy,omitempty"`
	CreatedAt  string `json:"createdAt"`
}

// LoginResult carries either a minted token or an MFA challenge.
type LoginResult struct {
	MFARequired bool   `json:"mfaRequired,omitempty"`
	Token       string `json:"token,omitempty"`
	User        *User  `json:"user,omitempty"`
}

// MintRequest is what authz needs to issue the access token.
type MintRequest struct {
	UserID     string
	ProviderID string
	PartnerID  string
	Role       string
	SessionID  string
}

// ---- driven ports (owned by the domain) ----

type Store interface {
	Ping(ctx context.Context) error
	CreateUser(ctx context.Context, u *User) error
	GetUserByEmail(ctx context.Context, providerID, email string) (*User, error)
	GetUser(ctx context.Context, id string) (*User, error)
	ListUsers(ctx context.Context, providerID, q string) ([]User, error)
	SetUserStatus(ctx context.Context, providerID, id, status string) error

	CreateSession(ctx context.Context, userID, token string, expiresAt time.Time) error
	GetSessionUser(ctx context.Context, token string) (*User, error)
	DeleteSession(ctx context.Context, token string) error
	DeleteSessionsByUser(ctx context.Context, providerID, userID string) error

	GetMFA(ctx context.Context, userID string) (secret string, enabled bool, err error)
	SetMFA(ctx context.Context, userID, secret string, enabled bool) error

	CreateInvite(ctx context.Context, in *Invite) error
	PendingInvite(ctx context.Context, providerID, email string) (*Invite, error)
	ListInvites(ctx context.Context, providerID string) ([]Invite, error)
	RevokeInvite(ctx context.Context, providerID, id string) error
	GetInviteByToken(ctx context.Context, token string) (*Invite, error)
	// AcceptInviteTx marks the invite accepted and inserts the user atomically.
	AcceptInviteTx(ctx context.Context, inviteID string, u *User) error
	ExpireInvite(ctx context.Context, id string) error
}

// ProviderDirectory resolves tenant slugs (provider-service upstream).
type ProviderDirectory interface {
	ResolveSlug(ctx context.Context, slug string) (providerID string, err error)
}

// TokenMinter mints signed access tokens (authz-service upstream).
type TokenMinter interface {
	Mint(ctx context.Context, req MintRequest) (token string, err error)
}

// Publisher publishes domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the authentication use cases.
type Service struct {
	store     Store
	providers ProviderDirectory
	minter    TokenMinter
	throttle  *loginThrottle
}

func NewService(store Store, providers ProviderDirectory, minter TokenMinter) *Service {
	return &Service{store: store, providers: providers, minter: minter, throttle: newLoginThrottle()}
}

func (s *Service) Status(ctx context.Context) (map[string]string, error) {
	if s.store == nil {
		return map[string]string{"db": "not configured"}, nil
	}
	if err := s.store.Ping(ctx); err != nil {
		return nil, err
	}
	return map[string]string{"db": "up"}, nil
}

func newToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// Login validates credentials and returns a signed access token. The
// provider slug is resolved synchronously against provider-service — if
// that dependency is down, logins fail closed (documented blast radius).
func (s *Service) Login(ctx context.Context, providerSlug, email, password, mfaCode string) (*LoginResult, error) {
	if providerSlug == "" || email == "" || password == "" {
		return nil, ErrInvalidInput
	}
	key := providerSlug + "|" + email
	// IAM-R14: a key inside the lockout window is rejected before any
	// credential check, so throttled attempts cost no bcrypt or upstream call.
	if s.throttle.blocked(key) {
		return nil, ErrTooManyAttempts
	}
	providerID, err := s.providers.ResolveSlug(ctx, providerSlug)
	if err != nil {
		s.throttle.fail(key)
		return nil, ErrUnauthorized
	}
	// IAM-R01: login fails closed unless the tenant user is active and the bcrypt password matches.
	u, err := s.store.GetUserByEmail(ctx, providerID, email)
	if err != nil || u.Status != "active" || !CheckPassword(u.PasswordHash, password) {
		s.throttle.fail(key)
		return nil, ErrUnauthorized
	}
	if secret, enabled, merr := s.store.GetMFA(ctx, u.ID); merr == nil && enabled {
		if mfaCode == "" {
			return &LoginResult{MFARequired: true}, nil
		}
		// IAM-R03: enabled MFA rejects a wrong TOTP before session creation.
		if !VerifyTOTP(secret, mfaCode) {
			s.throttle.fail(key)
			return nil, ErrInvalidTOTP
		}
	}
	s.throttle.reset(key)
	sid, err := newToken()
	if err != nil {
		return nil, err
	}
	// IAM-R02: successful login creates a 12-hour session before minting tenant-scoped token identity.
	if err := s.store.CreateSession(ctx, u.ID, sid, time.Now().UTC().Add(sessionTTL)); err != nil {
		return nil, err
	}
	token, err := s.minter.Mint(ctx, MintRequest{
		UserID: u.ID, ProviderID: u.ProviderID, PartnerID: u.PartnerID,
		Role: u.Role, SessionID: sid,
	})
	if err != nil {
		return nil, err
	}
	return &LoginResult{Token: token, User: u}, nil
}

// IAM-R05: logout deletes only the presented session.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	return s.store.DeleteSession(ctx, sessionID)
}

// Introspect reports whether a session id is still valid — used by
// revocation-aware callers.
func (s *Service) Introspect(ctx context.Context, sessionID string) (*User, error) {
	return s.store.GetSessionUser(ctx, sessionID)
}

func (s *Service) GetUser(ctx context.Context, id string) (*User, error) {
	return s.store.GetUser(ctx, id)
}

// IAM-R06: user creation requires tenant identity and reserves system_admin creation to system_admin actors.
func (s *Service) CreateUser(ctx context.Context, actorRole, providerID, partnerID, email, name, password, role string) (*User, error) {
	if role == "system_admin" && actorRole != "system_admin" {
		return nil, ErrForbidden
	}
	if email == "" || name == "" || password == "" || providerID == "" {
		return nil, ErrInvalidInput
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	u := &User{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		Email: email, Name: name, PasswordHash: hash, Role: role,
		Status: "active", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateUser(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// BootstrapUser creates a user via the internal provisioning path; the
// provider slug is resolved like login does.
func (s *Service) BootstrapUser(ctx context.Context, providerSlug, email, name, password, role string) (*User, error) {
	providerID, err := s.providers.ResolveSlug(ctx, providerSlug)
	if err != nil {
		return nil, ErrInvalidInput
	}
	return s.CreateUser(ctx, "system_admin", providerID, "", email, name, password, role)
}

func (s *Service) ListUsers(ctx context.Context, providerID, q string) ([]User, error) {
	return s.store.ListUsers(ctx, providerID, q)
}

// IAM-R07: only active or blocked are valid user statuses.
func (s *Service) SetUserStatus(ctx context.Context, providerID, id, status string) error {
	if status != "active" && status != "blocked" {
		return ErrInvalidInput
	}
	return s.store.SetUserStatus(ctx, providerID, id, status)
}

// IAM-R05: user revocation deletes every session of that user in the tenant.
func (s *Service) RevokeUserSessions(ctx context.Context, providerID, userID string) error {
	return s.store.DeleteSessionsByUser(ctx, providerID, userID)
}

// ---- MFA ----

func (s *Service) EnrollMFA(ctx context.Context, userID string) (string, error) {
	secret, err := GenerateMFASecret()
	if err != nil {
		return "", err
	}
	if err := s.store.SetMFA(ctx, userID, secret, false); err != nil {
		return "", err
	}
	return secret, nil
}

func (s *Service) ConfirmMFA(ctx context.Context, userID, code string) error {
	secret, _, err := s.store.GetMFA(ctx, userID)
	if err != nil {
		return ErrNotFound
	}
	// IAM-R04: MFA confirmation uses the same RFC 6238 verification window.
	if !VerifyTOTP(secret, code) {
		return ErrInvalidTOTP
	}
	return s.store.SetMFA(ctx, userID, secret, true)
}

// ---- invites ----

// IAM-R08: invites conflict with existing users/pending invites and expire after seven days.
func (s *Service) CreateInvite(ctx context.Context, providerID, email, role, createdBy string) (*Invite, error) {
	if _, err := s.store.GetUserByEmail(ctx, providerID, email); err == nil {
		return nil, ErrConflict // email already a user
	}
	if p, err := s.store.PendingInvite(ctx, providerID, email); err == nil && p != nil {
		return nil, ErrConflict // pending invite exists
	}
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	in := &Invite{
		ID: platform.NewID(), ProviderID: providerID, Email: email, Role: role,
		Token: token, Status: "pending",
		ExpiresAt: time.Now().UTC().Add(inviteTTL).Format(time.RFC3339),
		CreatedBy: createdBy, CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateInvite(ctx, in); err != nil {
		return nil, err
	}
	return in, nil
}

func (s *Service) ListInvites(ctx context.Context, providerID string) ([]Invite, error) {
	return s.store.ListInvites(ctx, providerID)
}

func (s *Service) RevokeInvite(ctx context.Context, providerID, id string) error {
	return s.store.RevokeInvite(ctx, providerID, id)
}

// ResolveInvite is the public preview of an invite link.
func (s *Service) ResolveInvite(ctx context.Context, token string) (*Invite, error) {
	in, err := s.storeInviteByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return in, nil
}

// IAM-R10: invite acceptance atomically consumes the token and creates the active bcrypt user.
func (s *Service) AcceptInvite(ctx context.Context, token, name, password string) (*User, error) {
	in, err := s.storeInviteByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if name == "" || password == "" {
		return nil, ErrInvalidInput
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	u := &User{
		ID: platform.NewID(), ProviderID: in.ProviderID, Email: in.Email,
		Name: name, PasswordHash: hash, Role: in.Role,
		Status: "active", CreatedAt: nowRFC3339(),
	}
	if err := s.store.AcceptInviteTx(ctx, in.ID, u); err != nil {
		return nil, err
	}
	return u, nil
}

// IAM-R09: only pending unexpired invites are usable; expired pending invites are lazily expired.
func (s *Service) storeInviteByToken(ctx context.Context, token string) (*Invite, error) {
	in, err := s.store.GetInviteByToken(ctx, token)
	if err != nil {
		return nil, ErrNotFound
	}
	if in.Status != "pending" {
		return nil, ErrInviteInvalid
	}
	if exp, perr := time.Parse(time.RFC3339, in.ExpiresAt); perr == nil && time.Now().UTC().After(exp) {
		_ = s.store.ExpireInvite(ctx, in.ID) // lazy expiry
		return nil, ErrInviteInvalid
	}
	return in, nil
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
