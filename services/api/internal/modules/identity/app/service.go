// Package app holds Identity use cases: registration, login, refresh-token
// rotation, and logout. Owns no HTTP/SQL. Tokens are issued via the auth platform.
package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/atlas-commerce/api/internal/modules/identity/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
)

type Service struct {
	users      domain.UserRepository
	sessions   domain.SessionRepository
	hasher     domain.Hasher
	issuer     *auth.Issuer
	bus        *events.Bus
	clock      func() time.Time
	refreshTTL time.Duration
}

func NewService(
	users domain.UserRepository, sessions domain.SessionRepository, hasher domain.Hasher,
	issuer *auth.Issuer, bus *events.Bus, clock func() time.Time, refreshTTL time.Duration,
) *Service {
	return &Service{users: users, sessions: sessions, hasher: hasher,
		issuer: issuer, bus: bus, clock: clock, refreshTTL: refreshTTL}
}

// ── DTOs ──────────────────────────────────────────────────────────────────
type RegisterInput struct {
	Email, Password, FullName string
	Role                      domain.Role // defaults to customer if empty
}

type LoginInput struct {
	Email, Password, IP, UserAgent string
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

// Register creates an account (defaults to the customer role) and returns tokens.
func (s *Service) Register(ctx context.Context, in RegisterInput) (TokenPair, error) {
	if _, err := s.users.ByEmail(ctx, in.Email); err == nil {
		return TokenPair{}, domain.ErrEmailTaken
	}
	role := in.Role
	if role == "" || !role.Valid() {
		role = domain.RoleCustomer
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return TokenPair{}, err
	}
	now := s.clock()
	u := domain.User{
		ID: uuid.New(), Email: strings.ToLower(in.Email), PasswordHash: hash,
		FullName: in.FullName, Role: role, IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.users.Create(ctx, u); err != nil {
		return TokenPair{}, err
	}
	s.bus.Publish(ctx, domain.UserRegistered{UserID: u.ID, Email: u.Email, Role: u.Role})
	return s.issuePair(ctx, u, "", "")
}

// ProvisionExternal find-or-creates a local account for a federated identity
// (e.g. Supabase Auth). Lookup precedence: external_id, then email (links an existing
// account), else create a new customer with an unusable random password.
// Idempotent — repeated sign-ins resolve to the same user.
func (s *Service) ProvisionExternal(ctx context.Context, externalID, email, name string) (uuid.UUID, domain.Role, error) {
	if u, err := s.users.ByExternalID(ctx, externalID); err == nil {
		return u.ID, u.Role, nil
	}
	email = strings.ToLower(email)
	if u, err := s.users.ByEmail(ctx, email); err == nil {
		return u.ID, u.Role, nil
	}
	hash, err := s.hasher.Hash(randomSecret()) // unusable password (federated only)
	if err != nil {
		return uuid.Nil, "", err
	}
	now := s.clock()
	ext := externalID
	u := domain.User{
		ID: uuid.New(), Email: email, PasswordHash: hash, FullName: name,
		Role: domain.RoleCustomer, IsActive: true, ExternalID: &ext, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.users.Create(ctx, u); err != nil {
		return uuid.Nil, "", err
	}
	s.bus.Publish(ctx, domain.UserRegistered{UserID: u.ID, Email: u.Email, Role: u.Role})
	return u.ID, u.Role, nil
}

// Login verifies credentials and starts a new session.
func (s *Service) Login(ctx context.Context, in LoginInput) (TokenPair, error) {
	u, err := s.users.ByEmail(ctx, strings.ToLower(in.Email))
	if err != nil {
		return TokenPair{}, domain.ErrInvalidCredentials // don't leak which part failed
	}
	if !u.IsActive {
		return TokenPair{}, domain.ErrInactiveUser
	}
	if !s.hasher.Compare(u.PasswordHash, in.Password) {
		return TokenPair{}, domain.ErrInvalidCredentials
	}
	return s.issuePair(ctx, u, in.IP, in.UserAgent)
}

// Refresh validates the opaque refresh token, ROTATES it (one-time use), and
// returns a fresh pair. A reused/old token fails because its hash no longer matches.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	sid, secret, ok := splitRefresh(refreshToken)
	if !ok {
		return TokenPair{}, domain.ErrSessionNotFound
	}
	sess, err := s.sessions.ByID(ctx, sid)
	if err != nil {
		return TokenPair{}, domain.ErrSessionNotFound
	}
	now := s.clock()
	if !sess.IsActive(now) || sess.RefreshTokenHash != hashToken(secret) {
		return TokenPair{}, domain.ErrSessionExpired
	}
	u, err := s.users.ByID(ctx, sess.UserID)
	if err != nil || !u.IsActive {
		return TokenPair{}, domain.ErrInactiveUser
	}

	newSecret := randomSecret()
	exp := now.Add(s.refreshTTL)
	if err := s.sessions.Rotate(ctx, sess.ID, hashToken(newSecret), exp, now); err != nil {
		return TokenPair{}, err
	}
	access, accessExp, err := s.issuer.Sign(u.ID, string(u.Role), sess.ID.String())
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: sess.ID.String() + "." + newSecret,
		ExpiresIn:    int(time.Until(accessExp).Seconds()),
	}, nil
}

// Logout revokes the session behind a refresh token.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	sid, _, ok := splitRefresh(refreshToken)
	if !ok {
		return nil // idempotent
	}
	now := s.clock()
	sess, err := s.sessions.ByID(ctx, sid)
	if err != nil {
		return nil
	}
	if err := s.sessions.Revoke(ctx, sid, now); err != nil {
		return err
	}
	s.bus.Publish(ctx, domain.UserLoggedOut{UserID: sess.UserID, SessionID: sid})
	return nil
}

// issuePair creates a session + access token (used by Register and Login).
func (s *Service) issuePair(ctx context.Context, u domain.User, ip, ua string) (TokenPair, error) {
	now := s.clock()
	secret := randomSecret()
	sess := domain.Session{
		ID: uuid.New(), UserID: u.ID, RefreshTokenHash: hashToken(secret),
		UserAgent: ua, IP: ip, ExpiresAt: now.Add(s.refreshTTL),
		CreatedAt: now, LastUsedAt: now,
	}
	if err := s.sessions.Create(ctx, sess); err != nil {
		return TokenPair{}, err
	}
	access, accessExp, err := s.issuer.Sign(u.ID, string(u.Role), sess.ID.String())
	if err != nil {
		return TokenPair{}, err
	}
	s.bus.Publish(ctx, domain.UserLoggedIn{UserID: u.ID, SessionID: sess.ID, IP: ip})
	return TokenPair{
		AccessToken:  access,
		RefreshToken: sess.ID.String() + "." + secret,
		ExpiresIn:    int(time.Until(accessExp).Seconds()),
	}, nil
}

// ── token helpers ─────────────────────────────────────────────────────────
func randomSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashToken(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func splitRefresh(token string) (uuid.UUID, string, bool) {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return uuid.Nil, "", false
	}
	id, err := uuid.Parse(parts[0])
	if err != nil {
		return uuid.Nil, "", false
	}
	return id, parts[1], true
}
