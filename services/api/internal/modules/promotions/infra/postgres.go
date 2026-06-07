package infra

import (
	"context"

	"github.com/atlas-commerce/api/internal/modules/promotions/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{ pool *pgxpool.Pool }

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) Create(ctx context.Context, c domain.Coupon) error {
	const q = `INSERT INTO coupons
	  (id, code, kind, value, currency, min_subtotal, max_redemptions, starts_at, expires_at, is_active)
	  VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	_, err := r.pool.Exec(ctx, q, c.ID, c.Code, string(c.Kind), c.Value, c.Currency,
		c.MinSubtotal, c.MaxRedemptions, c.StartsAt, c.ExpiresAt, c.Active)
	return err
}

func (r *Repo) ExistsByCode(ctx context.Context, code string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM coupons WHERE code = $1)`, code).Scan(&exists)
	return exists, err
}

func (r *Repo) List(ctx context.Context) ([]domain.Coupon, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, code, kind, value, currency, min_subtotal, max_redemptions, redeemed_count,
       starts_at, expires_at, is_active, created_at
FROM coupons ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Coupon
	for rows.Next() {
		var c domain.Coupon
		var kind string
		if err := rows.Scan(&c.ID, &c.Code, &kind, &c.Value, &c.Currency, &c.MinSubtotal,
			&c.MaxRedemptions, &c.RedeemedCount, &c.StartsAt, &c.ExpiresAt, &c.Active, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.Kind = domain.Kind(kind)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repo) Deactivate(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `UPDATE coupons SET is_active = false WHERE id = $1`, id)
	return err
}
