// Package infra adapts Orders ports to PostgreSQL. Order creation and FSM
// transitions are transactional; the timeline is append-only.
package infra

import (
	"context"
	"errors"
	"fmt"

	"github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{ pool *pgxpool.Pool }

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) NextNumber(ctx context.Context) (string, error) {
	var n int64
	if err := r.pool.QueryRow(ctx, `SELECT nextval('order_number_seq')`).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("ATL-%d", n), nil
}

func (r *Repo) Create(ctx context.Context, o domain.Order, first domain.TimelineEntry) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
INSERT INTO orders (id, number, user_id, status, subtotal, discount, shipping, tax, total, currency, coupon_id, version, placed_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		o.ID, o.Number, o.UserID, string(o.Status), o.Subtotal, o.Discount, o.Shipping,
		o.Tax, o.Total, o.Currency, o.CouponID, o.Version, o.PlacedAt); err != nil {
		return err
	}

	for _, l := range o.Lines {
		// Snapshot product title + sku code at placement time.
		if _, err := tx.Exec(ctx, `
INSERT INTO order_lines (id, order_id, sku_id, title_snapshot, sku_snapshot, unit_price, qty, line_total)
SELECT $1, $2, s.id, p.title, s.code, $4, $5, $6
FROM skus s
JOIN product_variants pv ON pv.id = s.variant_id
JOIN products p ON p.id = pv.product_id
WHERE s.id = $3`,
			uuid.New(), o.ID, l.SKUID, l.UnitPrice, l.Qty, l.LineTotal); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO order_events (id, order_id, from_status, to_status, note, actor_id)
VALUES ($1,$2,NULL,$3,$4,$5)`,
		uuid.New(), o.ID, string(first.To), first.Note, first.ActorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) ByID(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	var o domain.Order
	var status string
	err := r.pool.QueryRow(ctx, `
SELECT id, number, user_id, status, subtotal, discount, shipping, tax, total, currency, coupon_id, version, placed_at
FROM orders WHERE id = $1`, id).Scan(
		&o.ID, &o.Number, &o.UserID, &status, &o.Subtotal, &o.Discount, &o.Shipping,
		&o.Tax, &o.Total, &o.Currency, &o.CouponID, &o.Version, &o.PlacedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, domain.ErrOrderNotFound
	}
	if err != nil {
		return domain.Order{}, err
	}
	o.Status = domain.Status(status)

	lineRows, err := r.pool.Query(ctx, `
SELECT id, sku_id, title_snapshot, sku_snapshot, unit_price, qty, line_total
FROM order_lines WHERE order_id = $1`, id)
	if err != nil {
		return domain.Order{}, err
	}
	for lineRows.Next() {
		var l domain.OrderLine
		if err := lineRows.Scan(&l.ID, &l.SKUID, &l.TitleSnapshot, &l.SKUSnapshot, &l.UnitPrice, &l.Qty, &l.LineTotal); err != nil {
			lineRows.Close()
			return domain.Order{}, err
		}
		o.Lines = append(o.Lines, l)
	}
	lineRows.Close()

	evRows, err := r.pool.Query(ctx, `
SELECT from_status, to_status, note, actor_id, created_at
FROM order_events WHERE order_id = $1 ORDER BY created_at`, id)
	if err != nil {
		return domain.Order{}, err
	}
	defer evRows.Close()
	for evRows.Next() {
		var e domain.TimelineEntry
		var from *string
		var to string
		if err := evRows.Scan(&from, &to, &e.Note, &e.ActorID, &e.CreatedAt); err != nil {
			return domain.Order{}, err
		}
		if from != nil {
			fs := domain.Status(*from)
			e.From = &fs
		}
		e.To = domain.Status(to)
		o.Timeline = append(o.Timeline, e)
	}
	return o, evRows.Err()
}

func (r *Repo) List(ctx context.Context, status string, page, perPage int) ([]domain.Order, int, error) {
	args := []any{}
	where := "TRUE"
	if status != "" {
		args = append(args, status)
		where = "status = $1"
	}
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, perPage, (page-1)*perPage)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
SELECT id, number, user_id, status, total, currency, placed_at
FROM orders WHERE %s ORDER BY placed_at DESC LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []domain.Order
	for rows.Next() {
		var o domain.Order
		var st string
		if err := rows.Scan(&o.ID, &o.Number, &o.UserID, &st, &o.Total, &o.Currency, &o.PlacedAt); err != nil {
			return nil, 0, err
		}
		o.Status = domain.Status(st)
		out = append(out, o)
	}
	return out, total, rows.Err()
}

func (r *Repo) ListByUser(ctx context.Context, userID uuid.UUID, page, perPage int) ([]domain.Order, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT id, number, user_id, status, total, currency, placed_at
FROM orders WHERE user_id = $1 ORDER BY placed_at DESC LIMIT $2 OFFSET $3`,
		userID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []domain.Order
	for rows.Next() {
		var o domain.Order
		var st string
		if err := rows.Scan(&o.ID, &o.Number, &o.UserID, &st, &o.Total, &o.Currency, &o.PlacedAt); err != nil {
			return nil, 0, err
		}
		o.Status = domain.Status(st)
		out = append(out, o)
	}
	return out, total, rows.Err()
}

// Transition is optimistic-concurrency-safe: it only applies if the version matches.
func (r *Repo) Transition(ctx context.Context, id uuid.UUID, to domain.Status, entry domain.TimelineEntry, version int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `
UPDATE orders SET status = $2, version = version + 1, updated_at = now()
WHERE id = $1 AND version = $3`, id, string(to), version)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrIllegalTransition // version moved under us / not found
	}

	var fromStr *string
	if entry.From != nil {
		s := string(*entry.From)
		fromStr = &s
	}
	_, err = tx.Exec(ctx, `
INSERT INTO order_events (id, order_id, from_status, to_status, note, actor_id)
VALUES ($1,$2,$3,$4,$5,$6)`,
		uuid.New(), id, fromStr, string(to), entry.Note, entry.ActorID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) AppendNote(ctx context.Context, id uuid.UUID, entry domain.TimelineEntry) error {
	var fromStr *string
	if entry.From != nil {
		s := string(*entry.From)
		fromStr = &s
	}
	ct, err := r.pool.Exec(ctx, `
INSERT INTO order_events (id, order_id, from_status, to_status, note, actor_id)
SELECT $1, id, $3, $4, $5, $6 FROM orders WHERE id = $2`,
		uuid.New(), id, fromStr, string(entry.To), entry.Note, entry.ActorID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrOrderNotFound
	}
	return nil
}
