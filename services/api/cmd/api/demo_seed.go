package main

import (
	"context"
	"fmt"

	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func seedDemoData(ctx context.Context, pool *pgxpool.Pool) error {
	hasher := auth.NewBcryptHasher()
	adminHash, err := hasher.Hash("atlas12345")
	if err != nil {
		return err
	}
	customerHash, err := hasher.Hash("customer123")
	if err != nil {
		return err
	}

	adminID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	customerID := uuid.MustParse("00000000-0000-4000-8000-000000000002")
	if err := seedExec(ctx, pool, `INSERT INTO users (id, email, password_hash, full_name, role)
		VALUES ($1,'admin@atlas.dev',$2,'Atlas Admin','super_admin')
		ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash, role = EXCLUDED.role, is_active = true`,
		adminID, adminHash); err != nil {
		return err
	}
	if err := seedExec(ctx, pool, `INSERT INTO users (id, email, password_hash, full_name, role)
		VALUES ($1,'customer@atlas.dev',$2,'Demo Customer','customer')
		ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash, role = EXCLUDED.role, is_active = true`,
		customerID, customerHash); err != nil {
		return err
	}

	warehouseID := uuid.MustParse("00000000-0000-4000-8000-000000000010")
	brandID := uuid.MustParse("00000000-0000-4000-8000-000000000020")
	if err := seedExec(ctx, pool, `INSERT INTO warehouses (id, name, code)
		VALUES ($1,'Primary DC','DC-1') ON CONFLICT (code) DO NOTHING`, warehouseID); err != nil {
		return err
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM warehouses WHERE code='DC-1'`).Scan(&warehouseID); err != nil {
		return err
	}
	if err := seedExec(ctx, pool, `INSERT INTO brands (id, name, slug)
		VALUES ($1,'Atlas','atlas') ON CONFLICT (slug) DO NOTHING`, brandID); err != nil {
		return err
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM brands WHERE slug='atlas'`).Scan(&brandID); err != nil {
		return err
	}

	products := []struct {
		Slug, Title, Description, Category, CategoryName, Image string
		Price                                                   int64
		Stock                                                   int
	}{
		{"atlas-merino-tee", "Atlas Merino Tee", "A soft merino staple with an easy everyday fit.", "apparel", "Apparel", "https://images.unsplash.com/photo-1521572163474-6864f9cf17ab?auto=format&fit=crop&w=900&q=85", 59000, 120},
		{"atlas-tech-hoodie", "Atlas Tech Hoodie", "A comfortable midweight layer for cool mornings and late nights.", "apparel", "Apparel", "https://images.unsplash.com/photo-1556821840-3a63f95609a7?auto=format&fit=crop&w=900&q=85", 129000, 60},
		{"atlas-field-jacket", "Atlas Field Jacket", "A dependable overshirt-jacket with room to layer when the weather turns.", "apparel", "Apparel", "https://images.unsplash.com/photo-1591047139829-d91aecb6caea?auto=format&fit=crop&w=900&q=85", 219000, 25},
		{"canvas-weekender", "Canvas Weekender", "A roomy carryall for quick escapes and organized everyday hauling.", "accessories", "Accessories", "https://images.unsplash.com/photo-1553062407-98eeb64c6a62?auto=format&fit=crop&w=900&q=85", 84000, 34},
		{"trail-runner", "Trail Runner", "Lightweight trainers with dependable grip from pavement to path.", "footwear", "Footwear", "https://images.unsplash.com/photo-1542291026-7eec264c27ff?auto=format&fit=crop&w=900&q=85", 118000, 42},
		{"halo-table-lamp", "Halo Table Lamp", "Warm, focused light with a compact silhouette for desks and nightstands.", "home", "Home", "https://images.unsplash.com/photo-1507473885765-e6ed057f782c?auto=format&fit=crop&w=900&q=85", 76000, 18},
		{"stoneware-mug-set", "Stoneware Mug Set", "Four hand-finished mugs that make the morning ritual feel a little better.", "home", "Home", "https://images.unsplash.com/photo-1514228742587-6b1558fcca3d?auto=format&fit=crop&w=900&q=85", 42000, 55},
		{"everyday-headphones", "Everyday Headphones", "Comfortable wireless listening with clear sound and all-day battery.", "electronics", "Electronics", "https://images.unsplash.com/photo-1505740420928-5e560c06d30e?auto=format&fit=crop&w=900&q=85", 149000, 29},
		{"botanical-face-oil", "Botanical Face Oil", "A lightweight daily blend designed to soften and replenish.", "beauty", "Beauty", "https://images.unsplash.com/photo-1608248543803-ba4f8c70ae0b?auto=format&fit=crop&w=900&q=85", 36000, 70},
		{"packable-camp-blanket", "Packable Camp Blanket", "A warm, durable blanket for road trips, park days, and evenings outside.", "outdoors", "Outdoors", "https://images.unsplash.com/photo-1504851149312-7a075b496cc7?auto=format&fit=crop&w=900&q=85", 72000, 24},
	}

	skuIDs := map[string]uuid.UUID{}
	for _, p := range products {
		categoryID := uuid.New()
		if err := seedExec(ctx, pool, `INSERT INTO categories (id, name, slug)
			VALUES ($1,$2,$3) ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name`,
			categoryID, p.CategoryName, p.Category); err != nil {
			return err
		}
		if err := pool.QueryRow(ctx, `SELECT id FROM categories WHERE slug=$1`, p.Category).Scan(&categoryID); err != nil {
			return err
		}

		productID := uuid.New()
		if err := pool.QueryRow(ctx, `INSERT INTO products (id, brand_id, category_id, title, slug, description, status)
			VALUES ($1,$2,$3,$4,$5,$6,'active')
			ON CONFLICT (slug) DO UPDATE SET title = EXCLUDED.title, description = EXCLUDED.description, status = 'active'
			RETURNING id`,
			productID, brandID, categoryID, p.Title, p.Slug, p.Description).Scan(&productID); err != nil {
			return err
		}
		if err := seedExec(ctx, pool, `INSERT INTO product_images (id, product_id, url, alt, position)
			SELECT $1,$2,$3,$4,0
			WHERE NOT EXISTS (SELECT 1 FROM product_images WHERE product_id = $2)`,
			uuid.New(), productID, p.Image, p.Title); err != nil {
			return err
		}
		variantID := uuid.New()
		if err := seedExec(ctx, pool, `INSERT INTO product_variants (id, product_id, title, attributes, position)
			SELECT $1,$2,'Default','{}',0
			WHERE NOT EXISTS (SELECT 1 FROM product_variants WHERE product_id = $2 AND title = 'Default')`,
			variantID, productID); err != nil {
			return err
		}
		if err := pool.QueryRow(ctx, `SELECT id FROM product_variants WHERE product_id=$1 ORDER BY position, created_at LIMIT 1`, productID).Scan(&variantID); err != nil {
			return err
		}
		skuID := uuid.New()
		code := fmt.Sprintf("ATL-%s-STD", p.Slug)
		if err := pool.QueryRow(ctx, `INSERT INTO skus (id, variant_id, code, price_amount, price_currency)
			VALUES ($1,$2,$3,$4,'MXN')
			ON CONFLICT (code) DO UPDATE SET price_amount = EXCLUDED.price_amount, price_currency = EXCLUDED.price_currency
			RETURNING id`, skuID, variantID, code, p.Price).Scan(&skuID); err != nil {
			return err
		}
		skuIDs[p.Slug] = skuID
		if err := seedExec(ctx, pool, `INSERT INTO inventory_levels (sku_id, warehouse_id, on_hand, reorder_point)
			VALUES ($1,$2,$3,10)
			ON CONFLICT (sku_id, warehouse_id) DO UPDATE SET on_hand = EXCLUDED.on_hand`,
			skuID, warehouseID, p.Stock); err != nil {
			return err
		}
	}

	if err := seedExec(ctx, pool, `INSERT INTO coupons (id, code, kind, value, min_subtotal, is_active)
		VALUES ($1,'WELCOME10','percentage',10,0,true) ON CONFLICT (code) DO NOTHING`, uuid.New()); err != nil {
		return err
	}

	return seedDemoOrder(ctx, pool, adminID, customerID, skuIDs)
}

func seedDemoOrder(ctx context.Context, pool *pgxpool.Pool, adminID, customerID uuid.UUID, skuIDs map[string]uuid.UUID) error {
	tee := skuIDs["atlas-merino-tee"]
	hoodie := skuIDs["atlas-tech-hoodie"]
	if tee == uuid.Nil || hoodie == uuid.Nil {
		return nil
	}
	orderID := uuid.MustParse("00000000-0000-4000-8000-000000000101")
	line1ID := uuid.MustParse("00000000-0000-4000-8000-000000000111")
	line2ID := uuid.MustParse("00000000-0000-4000-8000-000000000112")
	if err := seedExec(ctx, pool, `INSERT INTO orders
		(id, number, user_id, status, subtotal, discount, shipping, tax, total, currency, version, placed_at, updated_at)
		VALUES ($1,'ATL-DEMO-001',$2,'shipped',258000,25800,0,0,232200,'MXN',4,now() - interval '2 days',now() - interval '6 hours')
		ON CONFLICT (number) DO UPDATE SET status = EXCLUDED.status, total = EXCLUDED.total`,
		orderID, customerID); err != nil {
		return err
	}
	if err := seedExec(ctx, pool, `INSERT INTO order_lines
		(id, order_id, sku_id, title_snapshot, sku_snapshot, unit_price, qty, line_total)
		VALUES
		($1,$2,$3,'Atlas Merino Tee','ATL-atlas-merino-tee-STD',59000,2,118000),
		($4,$2,$5,'Atlas Tech Hoodie','ATL-atlas-tech-hoodie-STD',140000,1,140000)
		ON CONFLICT DO NOTHING`,
		line1ID, orderID, tee, line2ID, hoodie); err != nil {
		return err
	}
	if err := seedExec(ctx, pool, `INSERT INTO fraud_scores (order_id, score, level, signals)
		VALUES ($1,0.672,'medium',
			'[{"code":"velocity_window","weight":18,"detail":"Two checkout attempts within the same hour"}]')
		ON CONFLICT (order_id) DO UPDATE SET score = EXCLUDED.score, level = EXCLUDED.level, signals = EXCLUDED.signals`,
		orderID); err != nil {
		return err
	}
	return seedExec(ctx, pool, `INSERT INTO audit_log (id, actor_id, action, entity_type, entity_id, metadata, created_at)
		VALUES
		($1,$2,'order.placed','order',$3,'{"source":"demo"}',now() - interval '2 days'),
		($4,$5,'order.state_changed','order',$3,'{"from":"packed","to":"shipped"}',now() - interval '6 hours')
		ON CONFLICT DO NOTHING`,
		uuid.New(), customerID, orderID, uuid.New(), adminID)
}

func seedExec(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) error {
	_, err := pool.Exec(ctx, sql, args...)
	return err
}
