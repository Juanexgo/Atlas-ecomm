// Package domain holds the Identity bounded context's business rules: users,
// roles, and secure sessions. Pure Go — no gin, no sql, no jwt.
package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUserNotFound       = errors.New("user not found")
	ErrSessionNotFound    = errors.New("session not found")
	ErrSessionExpired     = errors.New("session expired or revoked")
	ErrInactiveUser       = errors.New("user is inactive")
)

// Role is the RBAC role. Ordering (high→low privilege) is enforced in the policy.
type Role string

const (
	RoleSuperAdmin      Role = "super_admin"
	RoleOperationsMgr   Role = "operations_manager"
	RoleWarehouseMgr    Role = "warehouse_manager"
	RoleStoreManager    Role = "store_manager"
	RoleCustomerSupport Role = "customer_support"
	RoleCustomer        Role = "customer"
)

func (r Role) Valid() bool {
	switch r {
	case RoleSuperAdmin, RoleOperationsMgr, RoleWarehouseMgr,
		RoleStoreManager, RoleCustomerSupport, RoleCustomer:
		return true
	}
	return false
}

// User is the aggregate root for an account.
type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
	FullName     string
	Role         Role
	IsActive     bool
	ExternalID   *string // set for federated accounts; nil for password accounts
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Session backs one refresh token (rotated on use, revocable). The opaque token
// itself is never stored — only its hash.
type Session struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	RefreshTokenHash string
	UserAgent        string
	IP               string
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
	LastUsedAt       time.Time
}

func (s Session) IsActive(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt)
}

// ── Ports ───────────────────────────────────────────────────────────────────

type UserRepository interface {
	Create(ctx context.Context, u User) error
	ByEmail(ctx context.Context, email string) (User, error)
	ByID(ctx context.Context, id uuid.UUID) (User, error)
	ByExternalID(ctx context.Context, externalID string) (User, error)
}

type SessionRepository interface {
	Create(ctx context.Context, s Session) error
	ByID(ctx context.Context, id uuid.UUID) (Session, error)
	Rotate(ctx context.Context, id uuid.UUID, newHash string, expiresAt, now time.Time) error
	Revoke(ctx context.Context, id uuid.UUID, now time.Time) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID, now time.Time) error
}

// Hasher abstracts password hashing so the domain/app never import bcrypt directly.
type Hasher interface {
	Hash(plaintext string) (string, error)
	Compare(hash, plaintext string) bool
}

// ── Domain events ─────────────────────────────────────────────────────────

type UserRegistered struct {
	UserID uuid.UUID
	Email  string
	Role   Role
}

func (UserRegistered) Topic() string { return "auth.registered" }

type UserLoggedIn struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	IP        string
}

func (UserLoggedIn) Topic() string { return "auth.login" }

type UserLoggedOut struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
}

func (UserLoggedOut) Topic() string { return "auth.logout" }
