// Package infra adapts the Inventory domain ports to PostgreSQL via pgx.
// This is the only place SQL lives for this module.
package infra

import (
	"context"
	"errors"
	"time"

	"github.com/atlas-commerce/api/internal/modules/inventory/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UnitOfWork opens a transaction and exposes a Repository bound to it.
type UnitOfWork struct{ pool *pgxpool.Pool }

func NewUnitOfWork(pool *pgxpool.Pool) *UnitOfWork { return &UnitOfWork{pool: pool} }

func (u *UnitOfWork) Within(ctx context.Context, fn func(domain.Repository) error) error {
	tx, err := u.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op after commit
	if err := fn(&repo{tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type repo struct{ tx pgx.Tx }

// LockBestWarehouse locks the (sku, warehouse) row with the most available stock
// FOR UPDATE, serializing concurrent reservations and preventing oversell.
func (r *repo) LockBestWarehouse(ctx context.Context, skuID uuid.UUID, _ int) (domain.Level, error) {
	const q = `
SELECT il.sku_id, il.warehouse_id, il.on_hand, il.reorder_point, il.version,
       COALESCE(h.held, 0) AS held
FROM inventory_levels il
LEFT JOIN (
  SELECT sku_id, warehouse_id, SUM(qty) held
  FROM reservations WHERE status = 'held' GROUP BY sku_id, warehouse_id
) h ON h.sku_id = il.sku_id AND h.warehouse_id = il.warehouse_id
WHERE il.sku_id = $1
ORDER BY (il.on_hand - COALESCE(h.held,0)) DESC
LIMIT 1
FOR UPDATE OF il`
	var l domain.Level
	err := r.tx.QueryRow(ctx, q, skuID).Scan(
		&l.SKUID, &l.WarehouseID, &l.OnHand, &l.ReorderPoint, &l.Version, &l.Held)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Level{}, domain.ErrInsufficientStock
	}
	return l, err
}

func (r *repo) LockWarehouse(ctx context.Context, skuID, warehouseID uuid.UUID) (domain.Level, error) {
	const q = `
SELECT il.sku_id, il.warehouse_id, il.on_hand, il.reorder_point, il.version,
       COALESCE((SELECT SUM(qty) FROM reservations
                 WHERE sku_id = il.sku_id AND warehouse_id = il.warehouse_id AND status = 'held'), 0)
FROM inventory_levels il
WHERE il.sku_id = $1 AND il.warehouse_id = $2
FOR UPDATE`
	var l domain.Level
	err := r.tx.QueryRow(ctx, q, skuID, warehouseID).Scan(
		&l.SKUID, &l.WarehouseID, &l.OnHand, &l.ReorderPoint, &l.Version, &l.Held)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Level{}, domain.ErrInsufficientStock
	}
	return l, err
}

func (r *repo) ListLevels(ctx context.Context) ([]domain.LevelView, error) {
	const q = `
SELECT s.id, s.code, p.title, w.id, w.code, il.on_hand,
       COALESCE((SELECT SUM(qty) FROM reservations
                 WHERE sku_id = il.sku_id AND warehouse_id = il.warehouse_id AND status = 'held'), 0),
       il.reorder_point
FROM inventory_levels il
JOIN skus s ON s.id = il.sku_id
JOIN product_variants pv ON pv.id = s.variant_id
JOIN products p ON p.id = pv.product_id
JOIN warehouses w ON w.id = il.warehouse_id
ORDER BY p.title, s.code, w.code`
	rows, err := r.tx.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.LevelView
	for rows.Next() {
		var l domain.LevelView
		if err := rows.Scan(&l.SKUID, &l.SKUCode, &l.ProductTitle, &l.WarehouseID,
			&l.WarehouseCode, &l.OnHand, &l.Held, &l.ReorderPoint); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *repo) SaveReservation(ctx context.Context, res domain.Reservation) error {
	const q = `INSERT INTO reservations
   (id, sku_id, warehouse_id, qty, status, ref_type, ref_id, expires_at, created_at)
   VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`
	_, err := r.tx.Exec(ctx, q, res.ID, res.SKUID, res.WarehouseID, res.Qty,
		string(res.Status), res.RefType, res.RefID, res.ExpiresAt, res.CreatedAt)
	return err
}

// UpdateLevelHeld bumps version optimistically; mismatch => ErrConcurrentUpdate.
func (r *repo) UpdateLevelHeld(ctx context.Context, l domain.Level) error {
	const q = `UPDATE inventory_levels SET version = version + 1, updated_at = now()
	           WHERE sku_id = $1 AND warehouse_id = $2 AND version = $3`
	ct, err := r.tx.Exec(ctx, q, l.SKUID, l.WarehouseID, l.Version)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrConcurrentUpdate
	}
	return nil
}

func (r *repo) ReservationsByRef(ctx context.Context, refType string, refID uuid.UUID) ([]domain.Reservation, error) {
	const q = `SELECT id, sku_id, warehouse_id, qty, status, ref_type, ref_id, expires_at, created_at
	           FROM reservations WHERE ref_type = $1 AND ref_id = $2`
	rows, err := r.tx.Query(ctx, q, refType, refID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReservations(rows)
}

func (r *repo) UpdateReservationStatus(ctx context.Context, id uuid.UUID, s domain.ReservationStatus, now time.Time) error {
	const q = `UPDATE reservations SET status = $2, resolved_at = $3 WHERE id = $1`
	_, err := r.tx.Exec(ctx, q, id, string(s), now)
	return err
}

func (r *repo) ExpiredHeld(ctx context.Context, now time.Time, limit int) ([]domain.Reservation, error) {
	const q = `SELECT id, sku_id, warehouse_id, qty, status, ref_type, ref_id, expires_at, created_at
	           FROM reservations WHERE status = 'held' AND expires_at < $1
	           ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED`
	rows, err := r.tx.Query(ctx, q, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReservations(rows)
}

func (r *repo) AdjustOnHand(ctx context.Context, skuID, warehouseID uuid.UUID, delta int) error {
	const q = `UPDATE inventory_levels SET on_hand = on_hand + $3, version = version + 1, updated_at = now()
	           WHERE sku_id = $1 AND warehouse_id = $2`
	_, err := r.tx.Exec(ctx, q, skuID, warehouseID, delta)
	return err
}

func (r *repo) AppendLedger(ctx context.Context, e domain.LedgerEntry) error {
	const q = `INSERT INTO inventory_ledger (id, sku_id, warehouse_id, qty_delta, reason, ref_type, ref_id, actor_id)
	           VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`
	_, err := r.tx.Exec(ctx, q, e.ID, e.SKUID, e.WarehouseID, e.QtyDelta, e.Reason, e.RefType, e.RefID, e.ActorID)
	return err
}

func (r *repo) ListWarehouses(ctx context.Context) ([]domain.WarehouseView, error) {
	rows, err := r.tx.Query(ctx, `SELECT id, code, name FROM warehouses WHERE is_active ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WarehouseView
	for rows.Next() {
		var w domain.WarehouseView
		if err := rows.Scan(&w.ID, &w.Code, &w.Name); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *repo) CreateTransfer(ctx context.Context, transfer domain.Transfer) error {
	if _, err := r.tx.Exec(ctx, `
INSERT INTO inventory_transfers (id, from_warehouse, to_warehouse, status, created_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$6)`,
		transfer.ID, transfer.FromWarehouse.ID, transfer.ToWarehouse.ID, string(transfer.Status), transfer.CreatedBy, transfer.CreatedAt); err != nil {
		return err
	}
	for _, line := range transfer.Lines {
		if _, err := r.tx.Exec(ctx, `
INSERT INTO inventory_transfer_lines (id, transfer_id, sku_id, qty)
VALUES ($1,$2,$3,$4)`, line.ID, transfer.ID, line.SKUID, line.Qty); err != nil {
			return err
		}
	}
	return nil
}

func (r *repo) ListTransfers(ctx context.Context, limit int) ([]domain.Transfer, error) {
	rows, err := r.tx.Query(ctx, `
SELECT t.id, fw.id, fw.code, fw.name, tw.id, tw.code, tw.name, t.status,
       t.created_by, t.created_at, t.updated_at, t.received_at,
       tl.id, tl.sku_id, s.code, tl.qty
FROM inventory_transfers t
JOIN warehouses fw ON fw.id = t.from_warehouse
JOIN warehouses tw ON tw.id = t.to_warehouse
JOIN inventory_transfer_lines tl ON tl.transfer_id = t.id
JOIN skus s ON s.id = tl.sku_id
ORDER BY t.created_at DESC, tl.id
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTransfers(rows)
}

func (r *repo) LockTransfer(ctx context.Context, id uuid.UUID) (domain.Transfer, error) {
	rows, err := r.tx.Query(ctx, `
SELECT t.id, fw.id, fw.code, fw.name, tw.id, tw.code, tw.name, t.status,
       t.created_by, t.created_at, t.updated_at, t.received_at,
       tl.id, tl.sku_id, s.code, tl.qty
FROM inventory_transfers t
JOIN warehouses fw ON fw.id = t.from_warehouse
JOIN warehouses tw ON tw.id = t.to_warehouse
JOIN inventory_transfer_lines tl ON tl.transfer_id = t.id
JOIN skus s ON s.id = tl.sku_id
WHERE t.id = $1
FOR UPDATE OF t`, id)
	if err != nil {
		return domain.Transfer{}, err
	}
	defer rows.Close()
	items, err := scanTransfers(rows)
	if err != nil {
		return domain.Transfer{}, err
	}
	if len(items) == 0 {
		return domain.Transfer{}, domain.ErrTransferNotFound
	}
	return items[0], nil
}

func (r *repo) EnsureLevel(ctx context.Context, skuID, warehouseID uuid.UUID) error {
	_, err := r.tx.Exec(ctx, `
INSERT INTO inventory_levels (sku_id, warehouse_id, on_hand, reorder_point)
VALUES ($1,$2,0,0) ON CONFLICT (sku_id, warehouse_id) DO NOTHING`, skuID, warehouseID)
	return err
}

func (r *repo) UpdateTransferStatus(ctx context.Context, id uuid.UUID, status domain.TransferStatus, now time.Time) error {
	ct, err := r.tx.Exec(ctx, `
UPDATE inventory_transfers SET status = $2, updated_at = $3, received_at = $3 WHERE id = $1`,
		id, string(status), now)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrTransferNotFound
	}
	return nil
}

func scanTransfers(rows pgx.Rows) ([]domain.Transfer, error) {
	var out []domain.Transfer
	byID := map[uuid.UUID]int{}
	for rows.Next() {
		var transfer domain.Transfer
		var status string
		var line domain.TransferLine
		if err := rows.Scan(
			&transfer.ID,
			&transfer.FromWarehouse.ID, &transfer.FromWarehouse.Code, &transfer.FromWarehouse.Name,
			&transfer.ToWarehouse.ID, &transfer.ToWarehouse.Code, &transfer.ToWarehouse.Name,
			&status, &transfer.CreatedBy, &transfer.CreatedAt, &transfer.UpdatedAt, &transfer.ReceivedAt,
			&line.ID, &line.SKUID, &line.SKUCode, &line.Qty,
		); err != nil {
			return nil, err
		}
		transfer.Status = domain.TransferStatus(status)
		if index, ok := byID[transfer.ID]; ok {
			out[index].Lines = append(out[index].Lines, line)
			continue
		}
		transfer.Lines = []domain.TransferLine{line}
		byID[transfer.ID] = len(out)
		out = append(out, transfer)
	}
	return out, rows.Err()
}

func scanReservations(rows pgx.Rows) ([]domain.Reservation, error) {
	var out []domain.Reservation
	for rows.Next() {
		var r domain.Reservation
		var status string
		if err := rows.Scan(&r.ID, &r.SKUID, &r.WarehouseID, &r.Qty, &status,
			&r.RefType, &r.RefID, &r.ExpiresAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Status = domain.ReservationStatus(status)
		out = append(out, r)
	}
	return out, rows.Err()
}
