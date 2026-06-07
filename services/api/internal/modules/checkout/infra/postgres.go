// Package infra adapts Checkout ports to PostgreSQL. PriceBook and CouponBook are
// read adapters over the catalog/promotions tables; SessionRepo persists sessions.
package infra

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/atlas-commerce/api/internal/modules/checkout/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ── PriceBook (reads skus table) ───────────────────────────────────────────
type PriceBook struct{ pool *pgxpool.Pool }

func NewPriceBook(pool *pgxpool.Pool) *PriceBook { return &PriceBook{pool: pool} }

func (p *PriceBook) PriceOf(ctx context.Context, skuIDs []uuid.UUID) (map[uuid.UUID]domain.Money, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, price_amount, price_currency FROM skus WHERE id = ANY($1)`, skuIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]domain.Money, len(skuIDs))
	for rows.Next() {
		var id uuid.UUID
		var amt int64
		var cur string
		if err := rows.Scan(&id, &amt, &cur); err != nil {
			return nil, err
		}
		out[id] = domain.Money{Amount: amt, Currency: cur}
	}
	return out, rows.Err()
}

// ── CouponBook (reads coupons table) ───────────────────────────────────────
type CouponBook struct{ pool *pgxpool.Pool }

func NewCouponBook(pool *pgxpool.Pool) *CouponBook { return &CouponBook{pool: pool} }

func (c *CouponBook) FindByCode(ctx context.Context, code string) (domain.Coupon, error) {
	const q = `SELECT id, code, kind, value, min_subtotal, expires_at, is_active
	           FROM coupons WHERE code = $1`
	var cp domain.Coupon
	var kind string
	err := c.pool.QueryRow(ctx, q, code).Scan(
		&cp.ID, &cp.Code, &kind, &cp.Value, &cp.MinSubtotal, &cp.ExpiresAt, &cp.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Coupon{}, domain.ErrCouponInvalid
	}
	cp.Kind = domain.DiscountKind(kind)
	return cp, err
}

// ── SessionRepo ────────────────────────────────────────────────────────────
type SessionRepo struct{ pool *pgxpool.Pool }

func NewSessionRepo(pool *pgxpool.Pool) *SessionRepo { return &SessionRepo{pool: pool} }

func (r *SessionRepo) Save(ctx context.Context, s domain.CheckoutSession) error {
	lines, _ := json.Marshal(s.Lines)
	const q = `INSERT INTO checkout_sessions
	  (id, user_id, status, coupon_id, subtotal, discount, total, currency, expires_at, created_at, lines)
	  VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`
	_, err := r.pool.Exec(ctx, q, s.ID, s.UserID, string(s.Status), s.CouponID,
		s.Subtotal, s.Discount, s.Total, s.Currency, s.ExpiresAt, s.CreatedAt, lines)
	return err
}

func (r *SessionRepo) ByID(ctx context.Context, id uuid.UUID) (domain.CheckoutSession, error) {
	const q = `SELECT id, user_id, status, coupon_id, subtotal, discount, total, currency,
	           expires_at, created_at, COALESCE(lines, '[]'::jsonb)
	           FROM checkout_sessions WHERE id = $1`
	var s domain.CheckoutSession
	var status string
	var lines []byte
	err := r.pool.QueryRow(ctx, q, id).Scan(&s.ID, &s.UserID, &status, &s.CouponID,
		&s.Subtotal, &s.Discount, &s.Total, &s.Currency, &s.ExpiresAt, &s.CreatedAt, &lines)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CheckoutSession{}, domain.ErrSessionNotFound
	}
	if err != nil {
		return domain.CheckoutSession{}, err
	}
	s.Status = domain.SessionStatus(status)
	_ = json.Unmarshal(lines, &s.Lines)
	return s, nil
}

func (r *SessionRepo) SetStatus(ctx context.Context, id uuid.UUID, status domain.SessionStatus) error {
	_, err := r.pool.Exec(ctx, `UPDATE checkout_sessions SET status = $2 WHERE id = $1`, id, string(status))
	return err
}
