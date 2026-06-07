// Package infra adapts Identity ports to PostgreSQL via pgx.
package infra

import (
	"context"
	"errors"
	"time"

	"github.com/atlas-commerce/api/internal/modules/identity/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepo struct{ pool *pgxpool.Pool }

func NewUserRepo(pool *pgxpool.Pool) *UserRepo { return &UserRepo{pool: pool} }

func (r *UserRepo) Create(ctx context.Context, u domain.User) error {
	const q = `INSERT INTO users (id, email, password_hash, full_name, role, is_active, external_id, created_at, updated_at)
	           VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`
	_, err := r.pool.Exec(ctx, q, u.ID, u.Email, u.PasswordHash, u.FullName,
		string(u.Role), u.IsActive, u.ExternalID, u.CreatedAt, u.UpdatedAt)
	return err
}

func (r *UserRepo) ByEmail(ctx context.Context, email string) (domain.User, error) {
	return r.scanOne(ctx, `WHERE email = $1`, email)
}
func (r *UserRepo) ByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return r.scanOne(ctx, `WHERE id = $1`, id)
}
func (r *UserRepo) ByExternalID(ctx context.Context, externalID string) (domain.User, error) {
	return r.scanOne(ctx, `WHERE external_id = $1`, externalID)
}

func (r *UserRepo) scanOne(ctx context.Context, where string, arg any) (domain.User, error) {
	const base = `SELECT id, email, password_hash, full_name, role, is_active, external_id, created_at, updated_at FROM users `
	var u domain.User
	var role string
	err := r.pool.QueryRow(ctx, base+where, arg).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &role, &u.IsActive, &u.ExternalID, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrUserNotFound
	}
	u.Role = domain.Role(role)
	return u, err
}

type SessionRepo struct{ pool *pgxpool.Pool }

func NewSessionRepo(pool *pgxpool.Pool) *SessionRepo { return &SessionRepo{pool: pool} }

func (r *SessionRepo) Create(ctx context.Context, s domain.Session) error {
	const q = `INSERT INTO sessions (id, user_id, refresh_token_hash, user_agent, ip, expires_at, created_at, last_used_at)
	           VALUES ($1,$2,$3,$4,NULLIF($5,'')::inet,$6,$7,$8)`
	_, err := r.pool.Exec(ctx, q, s.ID, s.UserID, s.RefreshTokenHash, s.UserAgent, s.IP,
		s.ExpiresAt, s.CreatedAt, s.LastUsedAt)
	return err
}

func (r *SessionRepo) ByID(ctx context.Context, id uuid.UUID) (domain.Session, error) {
	const q = `SELECT id, user_id, refresh_token_hash, COALESCE(user_agent,''), COALESCE(host(ip),''),
	           expires_at, revoked_at, created_at, last_used_at FROM sessions WHERE id = $1`
	var s domain.Session
	err := r.pool.QueryRow(ctx, q, id).Scan(&s.ID, &s.UserID, &s.RefreshTokenHash, &s.UserAgent,
		&s.IP, &s.ExpiresAt, &s.RevokedAt, &s.CreatedAt, &s.LastUsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Session{}, domain.ErrSessionNotFound
	}
	return s, err
}

func (r *SessionRepo) Rotate(ctx context.Context, id uuid.UUID, newHash string, expiresAt, now time.Time) error {
	const q = `UPDATE sessions SET refresh_token_hash = $2, expires_at = $3, last_used_at = $4
	           WHERE id = $1 AND revoked_at IS NULL`
	_, err := r.pool.Exec(ctx, q, id, newHash, expiresAt, now)
	return err
}

func (r *SessionRepo) Revoke(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE id = $1`, id, now)
	return err
}

func (r *SessionRepo) RevokeAllForUser(ctx context.Context, userID uuid.UUID, now time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, now)
	return err
}
