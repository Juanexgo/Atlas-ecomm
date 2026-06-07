package infra

import (
	"context"
	"errors"
	"fmt"

	"github.com/atlas-commerce/api/internal/modules/returns/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{ pool *pgxpool.Pool }

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) Create(ctx context.Context, rr domain.ReturnRequest) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`INSERT INTO return_requests (id, order_id, status, reason, refund_amount, currency)
		 VALUES ($1,$2,$3,$4,$5,$6)`,
		rr.ID, rr.OrderID, string(rr.Status), rr.Reason, rr.RefundAmount, currency(rr.Currency)); err != nil {
		return err
	}
	for _, l := range rr.Lines {
		if _, err := tx.Exec(ctx,
			`INSERT INTO return_lines (id, return_id, order_line_id, qty, restock)
			 VALUES ($1,$2,$3,$4,$5)`,
			l.ID, rr.ID, l.OrderLineID, l.Qty, l.Restock); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *Repo) ByID(ctx context.Context, id uuid.UUID) (domain.ReturnRequest, error) {
	var rr domain.ReturnRequest
	var status string
	err := r.pool.QueryRow(ctx,
		`SELECT rr.id, rr.order_id, o.number, rr.status, rr.reason, rr.refund_amount, rr.currency, rr.approved_by, rr.created_at
		 FROM return_requests rr JOIN orders o ON o.id = rr.order_id WHERE rr.id = $1`, id).Scan(
		&rr.ID, &rr.OrderID, &rr.OrderNumber, &status, &rr.Reason, &rr.RefundAmount, &rr.Currency, &rr.ApprovedBy, &rr.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ReturnRequest{}, domain.ErrReturnNotFound
	}
	if err != nil {
		return domain.ReturnRequest{}, err
	}
	rr.Status = domain.Status(status)

	rows, err := r.pool.Query(ctx,
		`SELECT rl.id, rl.order_line_id, ol.sku_id, rl.qty, rl.restock
		 FROM return_lines rl JOIN order_lines ol ON ol.id = rl.order_line_id
		 WHERE rl.return_id = $1`, id)
	if err != nil {
		return domain.ReturnRequest{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var l domain.Line
		if err := rows.Scan(&l.ID, &l.OrderLineID, &l.SKUID, &l.Qty, &l.Restock); err != nil {
			return domain.ReturnRequest{}, err
		}
		rr.Lines = append(rr.Lines, l)
	}
	return rr, rows.Err()
}

func (r *Repo) ListByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.ReturnRequest, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT rr.id, rr.order_id, o.number, rr.status, rr.reason, rr.refund_amount, rr.currency, rr.approved_by, rr.created_at
		 FROM return_requests rr JOIN orders o ON o.id = rr.order_id
		 WHERE rr.order_id = $1 ORDER BY rr.created_at DESC`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ReturnRequest
	for rows.Next() {
		var rr domain.ReturnRequest
		var status string
		if err := rows.Scan(&rr.ID, &rr.OrderID, &rr.OrderNumber, &status, &rr.Reason, &rr.RefundAmount, &rr.Currency, &rr.ApprovedBy, &rr.CreatedAt); err != nil {
			return nil, err
		}
		rr.Status = domain.Status(status)
		out = append(out, rr)
	}
	return out, rows.Err()
}

func (r *Repo) Update(ctx context.Context, rr domain.ReturnRequest) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE return_requests SET status = $2, refund_amount = $3, currency = $4, approved_by = $5, updated_at = now()
		 WHERE id = $1`,
		rr.ID, string(rr.Status), rr.RefundAmount, currency(rr.Currency), rr.ApprovedBy)
	return err
}

func (r *Repo) List(ctx context.Context, status string, page, perPage int) ([]domain.ReturnRequest, int, error) {
	args := []any{}
	where := "TRUE"
	if status != "" {
		args = append(args, status)
		where = "rr.status = $1"
	}
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM return_requests rr WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, perPage, (page-1)*perPage)
	rows, err := r.pool.Query(ctx, `
SELECT rr.id, rr.order_id, o.number, rr.status, rr.reason, rr.refund_amount, rr.currency, rr.approved_by, rr.created_at
FROM return_requests rr JOIN orders o ON o.id = rr.order_id
WHERE `+where+` ORDER BY rr.created_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []domain.ReturnRequest
	for rows.Next() {
		var rr domain.ReturnRequest
		var st string
		if err := rows.Scan(&rr.ID, &rr.OrderID, &rr.OrderNumber, &st, &rr.Reason, &rr.RefundAmount, &rr.Currency, &rr.ApprovedBy, &rr.CreatedAt); err != nil {
			return nil, 0, err
		}
		rr.Status = domain.Status(st)
		out = append(out, rr)
	}
	return out, total, rows.Err()
}

func currency(value string) string {
	if value == "" {
		return "USD"
	}
	return value
}

func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}

// Refunder writes an append-only refund payment row (mock gateway).
type Refunder struct{ pool *pgxpool.Pool }

func NewRefunder(pool *pgxpool.Pool) *Refunder { return &Refunder{pool: pool} }

func (g *Refunder) Refund(ctx context.Context, orderID uuid.UUID, amount int64, currency, idemKey string) error {
	_, err := g.pool.Exec(ctx,
		`INSERT INTO payments (id, order_id, idempotency_key, kind, amount, currency, status)
		 VALUES ($1,$2,$3,'refund',$4,$5,'succeeded')
		 ON CONFLICT (idempotency_key) DO NOTHING`,
		uuid.New(), orderID, idemKey, amount, currency)
	return err
}
