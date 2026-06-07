// Package infra adapts the Catalog ports to PostgreSQL. Read queries hydrate the
// product aggregate (variants, SKUs, images) and project available_to_sell from the
// inventory tables (on_hand − held reservations) — cross-context read via SQL view,
// not a cross-module import.
package infra

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/atlas-commerce/api/internal/modules/catalog/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{ pool *pgxpool.Pool }

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) List(ctx context.Context, q domain.ListQuery) ([]domain.Product, int, error) {
	args := []any{}
	where := []string{"p.deleted_at IS NULL", "p.status = 'active'"}

	if len(q.IDs) > 0 {
		args = append(args, q.IDs)
		where = append(where, "p.id = ANY($1)")
	} else if q.Text != "" {
		args = append(args, "%"+strings.ToLower(q.Text)+"%")
		where = append(where, "LOWER(p.title) LIKE $1")
	}
	if q.Category != "" {
		args = append(args, q.Category)
		where = append(where, "c.slug = $"+itoa(len(args)))
	}
	cond := strings.Join(where, " AND ")

	var total int
	countSQL := `SELECT COUNT(*) FROM products p LEFT JOIN categories c ON c.id = p.category_id WHERE ` + cond
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, q.PerPage, (q.Page-1)*q.PerPage)
	listSQL := `
SELECT p.id, p.title, p.slug, p.description, b.name, c.name,
       (SELECT AVG(rating)::float8 FROM reviews rv WHERE rv.product_id = p.id)
FROM products p
LEFT JOIN brands b ON b.id = p.brand_id
LEFT JOIN categories c ON c.id = p.category_id
WHERE ` + cond + `
ORDER BY p.created_at DESC
LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var products []domain.Product
	ids := []uuid.UUID{}
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(&p.ID, &p.Title, &p.Slug, &p.Description, &p.Brand, &p.Category, &p.Rating); err != nil {
			return nil, 0, err
		}
		products = append(products, p)
		ids = append(ids, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(products) == 0 {
		return products, total, nil
	}
	if err := r.hydrate(ctx, products, ids); err != nil {
		return nil, 0, err
	}
	return products, total, nil
}

func (r *Repo) BySlug(ctx context.Context, slug string) (domain.Product, error) {
	const q = `
SELECT p.id, p.title, p.slug, p.description, b.name, c.name,
       (SELECT AVG(rating)::float8 FROM reviews rv WHERE rv.product_id = p.id)
FROM products p
LEFT JOIN brands b ON b.id = p.brand_id
LEFT JOIN categories c ON c.id = p.category_id
WHERE p.slug = $1 AND p.deleted_at IS NULL`
	var p domain.Product
	err := r.pool.QueryRow(ctx, q, slug).Scan(&p.ID, &p.Title, &p.Slug, &p.Description, &p.Brand, &p.Category, &p.Rating)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Product{}, domain.ErrProductNotFound
	}
	if err != nil {
		return domain.Product{}, err
	}
	list := []domain.Product{p}
	if err := r.hydrate(ctx, list, []uuid.UUID{p.ID}); err != nil {
		return domain.Product{}, err
	}
	return list[0], nil
}

// hydrate batch-loads images, variants, and SKUs (+ projected availability) for a
// page of products, avoiding N+1 round-trips.
func (r *Repo) hydrate(ctx context.Context, products []domain.Product, ids []uuid.UUID) error {
	byID := map[uuid.UUID]*domain.Product{}
	for i := range products {
		byID[products[i].ID] = &products[i]
	}

	// images
	imgRows, err := r.pool.Query(ctx,
		`SELECT product_id, url FROM product_images WHERE product_id = ANY($1) ORDER BY position`, ids)
	if err != nil {
		return err
	}
	for imgRows.Next() {
		var pid uuid.UUID
		var url string
		if err := imgRows.Scan(&pid, &url); err != nil {
			imgRows.Close()
			return err
		}
		if p := byID[pid]; p != nil {
			p.Images = append(p.Images, url)
		}
	}
	imgRows.Close()

	// variants + skus + availability
	const skuSQL = `
SELECT pv.product_id, pv.id, pv.title, pv.attributes,
       s.id, s.code, s.price_amount, s.price_currency, s.compare_at,
       COALESCE((SELECT SUM(il.on_hand) FROM inventory_levels il WHERE il.sku_id = s.id), 0)
       - COALESCE((SELECT SUM(rsv.qty) FROM reservations rsv WHERE rsv.sku_id = s.id AND rsv.status = 'held'), 0)
FROM product_variants pv
JOIN skus s ON s.variant_id = pv.id
WHERE pv.product_id = ANY($1)
ORDER BY pv.position, pv.id`
	rows, err := r.pool.Query(ctx, skuSQL, ids)
	if err != nil {
		return err
	}
	defer rows.Close()

	variantIdx := map[uuid.UUID]int{} // variantID -> index within product.Variants
	for rows.Next() {
		var pid, vid, sid uuid.UUID
		var vtitle, code, currency string
		var attrs map[string]string
		var price int64
		var compareAt *int64
		var avail int
		if err := rows.Scan(&pid, &vid, &vtitle, &attrs, &sid, &code, &price, &currency, &compareAt, &avail); err != nil {
			return err
		}
		p := byID[pid]
		if p == nil {
			continue
		}
		idx, ok := variantIdx[vid]
		if !ok {
			p.Variants = append(p.Variants, domain.Variant{ID: vid, Title: vtitle, Attributes: attrs})
			idx = len(p.Variants) - 1
			variantIdx[vid] = idx
		}
		sku := domain.SKU{ID: sid, Code: code, Price: domain.Money{Amount: price, Currency: currency}, Available: avail}
		if compareAt != nil {
			sku.CompareAt = &domain.Money{Amount: *compareAt, Currency: currency}
		}
		p.Variants[idx].SKUs = append(p.Variants[idx].SKUs, sku)
	}
	return rows.Err()
}

func (r *Repo) Create(ctx context.Context, p domain.Product, variants []domain.Variant) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
INSERT INTO products (id, brand_id, category_id, title, slug, description, status)
VALUES (
  $1,
  (SELECT id FROM brands WHERE slug = $5 OR name = $5 LIMIT 1),
  (SELECT id FROM categories WHERE slug = $6 OR name = $6 LIMIT 1),
  $2, $3, $4, 'active'
)`, p.ID, p.Title, p.Slug, p.Description, deref(p.Brand), deref(p.Category)); err != nil {
		return err
	}
	for pos, img := range p.Images {
		if _, err := tx.Exec(ctx,
			`INSERT INTO product_images (id, product_id, url, position) VALUES ($1,$2,$3,$4)`,
			uuid.New(), p.ID, img, pos); err != nil {
			return err
		}
	}
	for vpos, v := range variants {
		vid := uuid.New()
		if _, err := tx.Exec(ctx,
			`INSERT INTO product_variants (id, product_id, title, attributes, position) VALUES ($1,$2,$3,$4,$5)`,
			vid, p.ID, v.Title, v.Attributes, vpos); err != nil {
			return err
		}
		for _, s := range v.SKUs {
			skuID := uuid.New()
			var compareAt *int64
			if s.CompareAt != nil {
				compareAt = &s.CompareAt.Amount
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO skus (id, variant_id, code, price_amount, price_currency, compare_at)
				 VALUES ($1,$2,$3,$4,$5,$6)`,
				skuID, vid, s.Code, s.Price.Amount, s.Price.Currency, compareAt); err != nil {
				return err
			}
			warehouseCode := s.WarehouseCode
			if warehouseCode == "" {
				warehouseCode = "DC-1"
			}
			ct, err := tx.Exec(ctx, `
INSERT INTO inventory_levels (sku_id, warehouse_id, on_hand, reorder_point)
SELECT $1, id, $3, $4 FROM warehouses WHERE code = $2 AND is_active
ON CONFLICT (sku_id, warehouse_id) DO NOTHING`,
				skuID, warehouseCode, s.InitialStock, s.ReorderPoint)
			if err != nil {
				return err
			}
			if ct.RowsAffected() == 0 {
				return fmt.Errorf("active warehouse %q not found", warehouseCode)
			}
		}
	}
	return tx.Commit(ctx)
}

func (r *Repo) Archive(ctx context.Context, id uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `UPDATE products SET status = 'archived', updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrProductNotFound
	}
	return nil
}

func (r *Repo) Update(ctx context.Context, in domain.ProductUpdate) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	ct, err := tx.Exec(ctx, `
UPDATE products SET
  brand_id = (SELECT id FROM brands WHERE slug = $5 OR name = $5 LIMIT 1),
  category_id = (SELECT id FROM categories WHERE slug = $6 OR name = $6 LIMIT 1),
  title = $2, slug = $3, description = $4, version = version + 1, updated_at = now()
WHERE id = $1 AND deleted_at IS NULL`,
		in.ID, in.Title, in.Slug, in.Description, deref(in.Brand), deref(in.Category))
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrProductNotFound
	}
	if in.Image != "" {
		ct, err = tx.Exec(ctx, `
UPDATE product_images SET url = $2 WHERE id = (
  SELECT id FROM product_images WHERE product_id = $1 ORDER BY position, id LIMIT 1
)`, in.ID, in.Image)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			if _, err := tx.Exec(ctx,
				`INSERT INTO product_images (id, product_id, url, position) VALUES ($1,$2,$3,0)`,
				uuid.New(), in.ID, in.Image); err != nil {
				return err
			}
		}
	}
	if in.SKUID != nil && in.Price != nil {
		var compareAt *int64
		if in.CompareAt != nil {
			compareAt = &in.CompareAt.Amount
		}
		if in.CompareAtSet {
			ct, err = tx.Exec(ctx,
				`UPDATE skus SET price_amount = $2, price_currency = $3, compare_at = $4 WHERE id = $1`,
				*in.SKUID, in.Price.Amount, in.Price.Currency, compareAt)
		} else {
			ct, err = tx.Exec(ctx,
				`UPDATE skus SET price_amount = $2, price_currency = $3 WHERE id = $1`,
				*in.SKUID, in.Price.Amount, in.Price.Currency)
		}
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return domain.ErrProductNotFound
		}
	}
	return tx.Commit(ctx)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// itoa avoids importing strconv for tiny positional placeholders.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
