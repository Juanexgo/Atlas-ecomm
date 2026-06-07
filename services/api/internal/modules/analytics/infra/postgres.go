package infra

import (
	"context"

	"github.com/atlas-commerce/api/internal/modules/analytics/app"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Reader struct{ pool *pgxpool.Pool }

func NewReader(pool *pgxpool.Pool) *Reader { return &Reader{pool: pool} }

func (r *Reader) Overview(ctx context.Context) (app.Overview, error) {
	// Initialize slices so JSON serializes [] (not null) when there's no data yet —
	// Go marshals a nil slice as null, which breaks array consumers on the client.
	o := app.Overview{
		Revenue:      app.Money{Currency: "USD"},
		AOV:          app.Money{Currency: "USD"},
		TopProducts:  []app.TopProduct{},
		LowInventory: []app.LowStock{},
	}

	// Revenue + order count (exclude cancelled).
	if err := r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(total),0), COUNT(*) FROM orders WHERE status <> 'cancelled'`).
		Scan(&o.Revenue.Amount, &o.Orders); err != nil {
		return o, err
	}
	if o.Orders > 0 {
		o.AOV.Amount = o.Revenue.Amount / int64(o.Orders)
	}

	// Return rate = returns / orders.
	var returnCount int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM return_requests`).Scan(&returnCount); err != nil {
		return o, err
	}
	if o.Orders > 0 {
		o.ReturnRate = round2(float64(returnCount) / float64(o.Orders))
	}

	// Customer growth = new customers (30d) / total customers.
	var newC, totalC int
	if err := r.pool.QueryRow(ctx, `
SELECT COUNT(*) FILTER (WHERE created_at > now() - interval '30 days'), COUNT(*)
FROM users WHERE role = 'customer'`).Scan(&newC, &totalC); err != nil {
		return o, err
	}
	if totalC > 0 {
		o.CustomerGrowth = round2(float64(newC) / float64(totalC))
	}

	// Top products by units sold.
	topRows, err := r.pool.Query(ctx, `
SELECT title_snapshot, SUM(qty)::int FROM order_lines
GROUP BY title_snapshot ORDER BY SUM(qty) DESC LIMIT 5`)
	if err != nil {
		return o, err
	}
	for topRows.Next() {
		var tp app.TopProduct
		if err := topRows.Scan(&tp.Title, &tp.Units); err != nil {
			topRows.Close()
			return o, err
		}
		o.TopProducts = append(o.TopProducts, tp)
	}
	topRows.Close()

	// Low-inventory SKUs (available_to_sell <= reorder_point).
	lowRows, err := r.pool.Query(ctx, `
SELECT s.code,
       (il.on_hand - COALESCE((SELECT SUM(qty) FROM reservations rsv
            WHERE rsv.sku_id = il.sku_id AND rsv.status = 'held'), 0))::int AS avail
FROM inventory_levels il
JOIN skus s ON s.id = il.sku_id
WHERE (il.on_hand - COALESCE((SELECT SUM(qty) FROM reservations rsv
            WHERE rsv.sku_id = il.sku_id AND rsv.status = 'held'), 0)) <= il.reorder_point
ORDER BY avail ASC LIMIT 10`)
	if err != nil {
		return o, err
	}
	defer lowRows.Close()
	for lowRows.Next() {
		var ls app.LowStock
		if err := lowRows.Scan(&ls.SKU, &ls.Available); err != nil {
			return o, err
		}
		o.LowInventory = append(o.LowInventory, ls)
	}
	return o, lowRows.Err()
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }
