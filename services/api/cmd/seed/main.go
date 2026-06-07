// Command seed populates a development database with a realistic starter dataset:
// operator + customer accounts, a warehouse, brands/categories, products with
// variants/SKUs and stock, and a coupon. Idempotent via ON CONFLICT.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/atlas-commerce/api/internal/platform/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	hasher := auth.NewBcryptHasher()
	adminHash, _ := hasher.Hash("atlas12345")
	custHash, _ := hasher.Hash("customer123")
	devAdminID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	devCustomerID := uuid.MustParse("00000000-0000-4000-8000-000000000002")

	mustExec(ctx, pool, `INSERT INTO users (id, email, password_hash, full_name, role)
		VALUES ($1,$2,$3,'Atlas Admin','super_admin') ON CONFLICT (email) DO NOTHING`,
		uuid.New(), "admin@atlas.dev", adminHash)
	mustExec(ctx, pool, `INSERT INTO users (id, email, password_hash, full_name, role)
		VALUES ($1,$2,$3,'Demo Customer','customer') ON CONFLICT (email) DO NOTHING`,
		uuid.New(), "customer@atlas.dev", custHash)
	mustExec(ctx, pool, `INSERT INTO users (id, email, password_hash, full_name, role)
		VALUES ($1,$2,$3,'Dev Admin Token Principal','super_admin')
		ON CONFLICT (id) DO UPDATE SET role = EXCLUDED.role, is_active = true`,
		devAdminID, "dev-admin-token@atlas.dev", adminHash)
	mustExec(ctx, pool, `INSERT INTO users (id, email, password_hash, full_name, role)
		VALUES ($1,$2,$3,'Dev Customer Token Principal','customer')
		ON CONFLICT (id) DO UPDATE SET role = EXCLUDED.role, is_active = true`,
		devCustomerID, "dev-customer-token@atlas.dev", custHash)

	var adminID, customerID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email='admin@atlas.dev'`).Scan(&adminID); err != nil {
		log.Fatalf("admin user: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email='customer@atlas.dev'`).Scan(&customerID); err != nil {
		log.Fatalf("customer user: %v", err)
	}

	wh := uuid.New()
	mustExec(ctx, pool, `INSERT INTO warehouses (id, name, code) VALUES ($1,'Primary DC','DC-1')
		ON CONFLICT (code) DO NOTHING`, wh)
	// resolve actual warehouse id (in case it already existed)
	_ = pool.QueryRow(ctx, `SELECT id FROM warehouses WHERE code='DC-1'`).Scan(&wh)
	west := uuid.New()
	mustExec(ctx, pool, `INSERT INTO warehouses (id, name, code) VALUES ($1,'West Coast DC','WEST-1')
		ON CONFLICT (code) DO NOTHING`, west)
	_ = pool.QueryRow(ctx, `SELECT id FROM warehouses WHERE code='WEST-1'`).Scan(&west)

	brand := uuid.New()
	mustExec(ctx, pool, `INSERT INTO brands (id, name, slug) VALUES ($1,'Atlas','atlas')
		ON CONFLICT (slug) DO NOTHING`, brand)
	_ = pool.QueryRow(ctx, `SELECT id FROM brands WHERE slug='atlas'`).Scan(&brand)

	products := []struct {
		title, slug, description, category, categoryName, image string
		price                                                   int64
		stock                                                   int
	}{
		{"Atlas Merino Tee", "atlas-merino-tee", "A soft merino staple with an easy everyday fit.", "apparel", "Apparel", "https://images.unsplash.com/photo-1521572163474-6864f9cf17ab?auto=format&fit=crop&w=900&q=85", 5900, 120},
		{"Atlas Tech Hoodie", "atlas-tech-hoodie", "A comfortable midweight layer for cool mornings and late nights.", "apparel", "Apparel", "https://images.unsplash.com/photo-1556821840-3a63f95609a7?auto=format&fit=crop&w=900&q=85", 12900, 60},
		{"Atlas Everyday Pant", "atlas-everyday-pant", "Clean-lined trousers built to move from workday to weekend.", "apparel", "Apparel", "https://images.unsplash.com/photo-1506629905607-d9c297d91e42?auto=format&fit=crop&w=900&q=85", 9900, 8},
		{"Atlas Field Jacket", "atlas-field-jacket", "A dependable overshirt-jacket with room to layer when the weather turns.", "apparel", "Apparel", "https://images.unsplash.com/photo-1591047139829-d91aecb6caea?auto=format&fit=crop&w=900&q=85", 21900, 25},
		{"Atlas Knit Cap", "atlas-knit-cap", "A ribbed knit staple for cold commutes, trail mornings, and everything between.", "accessories", "Accessories", "https://images.unsplash.com/photo-1521369909029-2afed882baee?auto=format&fit=crop&w=900&q=85", 2900, 4},
		{"Canvas Weekender", "canvas-weekender", "A roomy carryall for quick escapes and organized everyday hauling.", "accessories", "Accessories", "https://images.unsplash.com/photo-1553062407-98eeb64c6a62?auto=format&fit=crop&w=900&q=85", 8400, 34},
		{"Trail Runner", "trail-runner", "Lightweight trainers with dependable grip from pavement to path.", "footwear", "Footwear", "https://images.unsplash.com/photo-1542291026-7eec264c27ff?auto=format&fit=crop&w=900&q=85", 11800, 42},
		{"Halo Table Lamp", "halo-table-lamp", "Warm, focused light with a compact silhouette for desks and nightstands.", "home", "Home", "https://images.unsplash.com/photo-1507473885765-e6ed057f782c?auto=format&fit=crop&w=900&q=85", 7600, 18},
		{"Stoneware Mug Set", "stoneware-mug-set", "Four hand-finished mugs that make the morning ritual feel a little better.", "home", "Home", "https://images.unsplash.com/photo-1514228742587-6b1558fcca3d?auto=format&fit=crop&w=900&q=85", 4200, 55},
		{"Everyday Headphones", "everyday-headphones", "Comfortable wireless listening with clear sound and all-day battery.", "electronics", "Electronics", "https://images.unsplash.com/photo-1505740420928-5e560c06d30e?auto=format&fit=crop&w=900&q=85", 14900, 29},
		{"Minimal Desk Clock", "minimal-desk-clock", "A quiet, compact timepiece that keeps your workspace grounded.", "electronics", "Electronics", "https://images.unsplash.com/photo-1508685096489-7aacd43bd3b1?auto=format&fit=crop&w=900&q=85", 6800, 16},
		{"Botanical Face Oil", "botanical-face-oil", "A lightweight daily blend designed to soften and replenish.", "beauty", "Beauty", "https://images.unsplash.com/photo-1608248543803-ba4f8c70ae0b?auto=format&fit=crop&w=900&q=85", 3600, 70},
		{"Insulated Field Bottle", "insulated-field-bottle", "A sturdy vacuum bottle that keeps drinks cold through the long haul.", "outdoors", "Outdoors", "https://images.unsplash.com/photo-1602143407151-7111542de6e8?auto=format&fit=crop&w=900&q=85", 3200, 90},
		{"Packable Camp Blanket", "packable-camp-blanket", "A warm, durable blanket for road trips, park days, and evenings outside.", "outdoors", "Outdoors", "https://images.unsplash.com/photo-1504851149312-7a075b496cc7?auto=format&fit=crop&w=900&q=85", 7200, 24},
	}
	categories := make(map[string]uuid.UUID)
	productIDs := make(map[string]uuid.UUID)
	skuIDs := make(map[string]uuid.UUID)
	for _, p := range products {
		if _, ok := categories[p.category]; ok {
			continue
		}
		categoryID := uuid.New()
		mustExec(ctx, pool, `INSERT INTO categories (id, name, slug) VALUES ($1,$2,$3)
			ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name`, categoryID, p.categoryName, p.category)
		if err := pool.QueryRow(ctx, `SELECT id FROM categories WHERE slug=$1`, p.category).Scan(&categoryID); err != nil {
			log.Fatalf("category %s: %v", p.category, err)
		}
		categories[p.category] = categoryID
	}

	for i, p := range products {
		pid := uuid.New()
		err := pool.QueryRow(ctx, `INSERT INTO products (id, brand_id, category_id, title, slug, description, status)
			VALUES ($1,$2,$3,$4,$5,$6,'active') ON CONFLICT (slug) DO UPDATE
			SET brand_id = EXCLUDED.brand_id, category_id = EXCLUDED.category_id, title = EXCLUDED.title,
				description = EXCLUDED.description, status = EXCLUDED.status RETURNING id`,
			pid, brand, categories[p.category], p.title, p.slug, p.description).Scan(&pid)
		if err != nil {
			log.Fatalf("product %s: %v", p.slug, err)
		}
		productIDs[p.slug] = pid

		imageID := uuid.New()
		err = pool.QueryRow(ctx, `SELECT id FROM product_images WHERE product_id=$1 ORDER BY position, id LIMIT 1`, pid).Scan(&imageID)
		if errors.Is(err, pgx.ErrNoRows) {
			mustExec(ctx, pool, `INSERT INTO product_images (id, product_id, url, alt, position)
				VALUES ($1,$2,$3,$4,0)`, imageID, pid, p.image, p.title)
		} else if err != nil {
			log.Fatalf("image %s: %v", p.slug, err)
		} else {
			mustExec(ctx, pool, `UPDATE product_images SET url=$2, alt=$3 WHERE id=$1`, imageID, p.image, p.title)
		}

		vid := uuid.New()
		err = pool.QueryRow(ctx, `SELECT id FROM product_variants WHERE product_id=$1 AND title='Default'
			ORDER BY created_at, id LIMIT 1`, pid).Scan(&vid)
		if errors.Is(err, pgx.ErrNoRows) {
			mustExec(ctx, pool, `INSERT INTO product_variants (id, product_id, title, attributes, position)
				VALUES ($1,$2,'Default','{}',0)`, vid, pid)
		} else if err != nil {
			log.Fatalf("variant %s: %v", p.slug, err)
		}

		sku := uuid.New()
		code := fmt.Sprintf("ATL-%s-STD", p.slug)
		price := p.price * 10
		var compareAt *int64
		if i%4 == 1 || i%4 == 3 {
			was := price + (price / 5)
			compareAt = &was
		}
		err = pool.QueryRow(ctx, `INSERT INTO skus (id, variant_id, code, price_amount, price_currency, compare_at)
			VALUES ($1,$2,$3,$4,'MXN',$5) ON CONFLICT (code) DO UPDATE
			SET price_amount = EXCLUDED.price_amount,
			    price_currency = EXCLUDED.price_currency,
			    compare_at = EXCLUDED.compare_at
			RETURNING id`,
			sku, vid, code, price, compareAt).Scan(&sku)
		if err != nil {
			log.Fatalf("sku %s: %v", code, err)
		}
		skuIDs[p.slug] = sku
		mustExec(ctx, pool, `INSERT INTO inventory_levels (sku_id, warehouse_id, on_hand, reorder_point)
			VALUES ($1,$2,$3,10) ON CONFLICT (sku_id, warehouse_id) DO UPDATE SET on_hand = EXCLUDED.on_hand`,
			sku, wh, p.stock)
		mustExec(ctx, pool, `INSERT INTO inventory_levels (sku_id, warehouse_id, on_hand, reorder_point)
			VALUES ($1,$2,0,5) ON CONFLICT (sku_id, warehouse_id) DO NOTHING`, sku, west)
	}

	mustExec(ctx, pool, `INSERT INTO coupons (id, code, kind, value, min_subtotal, is_active)
		VALUES ($1,'WELCOME10','percentage',10,0,true) ON CONFLICT (code) DO NOTHING`, uuid.New())

	seedReviews(ctx, pool, customerID, productIDs)
	seedDemoStory(ctx, pool, adminID, customerID, wh, skuIDs)

	fmt.Println("✓ seed complete")
	fmt.Println("  admin@atlas.dev / atlas12345   (super_admin)")
	fmt.Println("  customer@atlas.dev / customer123 (customer)")
	fmt.Println("  coupon WELCOME10 (10% off)")
	fmt.Println("  demo order ATL-DEMO-001 includes payment, fraud, return, audit, and analytics data")
	fmt.Println("  prices are seeded in MXN with selected sale compare-at values")
	os.Exit(0)
}

func mustExec(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) {
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		log.Fatalf("seed exec failed: %v\nSQL: %s", err, sql)
	}
}

func seedReviews(ctx context.Context, pool *pgxpool.Pool, customerID uuid.UUID, productIDs map[string]uuid.UUID) {
	reviews := []struct {
		slug, title, body string
		rating            int
	}{
		{"atlas-merino-tee", "Soft and polished", "Light enough for warm days and sharp enough for dinner.", 5},
		{"atlas-tech-hoodie", "The layer I keep reaching for", "Warm without bulk, and the fabric feels premium.", 5},
		{"trail-runner", "Better grip than expected", "Comfortable for errands and weekend trails.", 4},
		{"stoneware-mug-set", "Instant kitchen upgrade", "Good weight, beautiful glaze, and no two mugs feel identical.", 5},
		{"everyday-headphones", "Clean sound, easy pairing", "Battery life has been excellent for travel days.", 4},
	}
	for _, r := range reviews {
		productID, ok := productIDs[r.slug]
		if !ok {
			continue
		}
		mustExec(ctx, pool, `INSERT INTO reviews (id, product_id, user_id, rating, title, body)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (product_id, user_id) DO UPDATE
			SET rating = EXCLUDED.rating, title = EXCLUDED.title, body = EXCLUDED.body`,
			uuid.New(), productID, customerID, r.rating, r.title, r.body)
	}
}

func seedDemoStory(ctx context.Context, pool *pgxpool.Pool, adminID, customerID, warehouseID uuid.UUID, skuIDs map[string]uuid.UUID) {
	tee := skuIDs["atlas-merino-tee"]
	hoodie := skuIDs["atlas-tech-hoodie"]
	if tee == uuid.Nil || hoodie == uuid.Nil {
		return
	}

	orderID := uuid.MustParse("00000000-0000-4000-8000-000000000101")
	line1ID := uuid.MustParse("00000000-0000-4000-8000-000000000111")
	line2ID := uuid.MustParse("00000000-0000-4000-8000-000000000112")
	returnID := uuid.MustParse("00000000-0000-4000-8000-000000000201")
	returnLineID := uuid.MustParse("00000000-0000-4000-8000-000000000211")
	paymentID := uuid.MustParse("00000000-0000-4000-8000-000000000301")

	mustExec(ctx, pool, `DELETE FROM return_lines WHERE return_id = $1`, returnID)
	mustExec(ctx, pool, `DELETE FROM return_requests WHERE id = $1`, returnID)
	mustExec(ctx, pool, `DELETE FROM fraud_scores WHERE order_id = $1`, orderID)
	mustExec(ctx, pool, `DELETE FROM payments WHERE order_id = $1`, orderID)
	mustExec(ctx, pool, `DELETE FROM order_events WHERE order_id = $1`, orderID)
	mustExec(ctx, pool, `DELETE FROM order_lines WHERE order_id = $1`, orderID)
	mustExec(ctx, pool, `DELETE FROM inventory_ledger WHERE ref_type = 'order' AND ref_id = $1`, orderID)
	mustExec(ctx, pool, `DELETE FROM audit_log WHERE entity_id IN ($1,$2)`, orderID, returnID)

	mustExec(ctx, pool, `INSERT INTO orders
		(id, number, user_id, status, subtotal, discount, shipping, tax, total, currency, shipping_addr, version, placed_at, updated_at)
		VALUES ($1,'ATL-DEMO-001',$2,'shipped',258000,25800,0,0,232200,'MXN',
			'{"city":"Merida","country":"MX","line1":"Demo address","postal_code":"97000"}',
			4, now() - interval '2 days', now() - interval '6 hours')
		ON CONFLICT (number) DO UPDATE SET
			id = EXCLUDED.id, user_id = EXCLUDED.user_id, status = EXCLUDED.status,
			subtotal = EXCLUDED.subtotal, discount = EXCLUDED.discount, total = EXCLUDED.total,
			currency = EXCLUDED.currency, version = EXCLUDED.version,
			placed_at = EXCLUDED.placed_at, updated_at = EXCLUDED.updated_at`,
		orderID, customerID)

	mustExec(ctx, pool, `INSERT INTO order_lines
		(id, order_id, sku_id, title_snapshot, sku_snapshot, unit_price, qty, line_total)
		VALUES
		($1,$2,$3,'Atlas Merino Tee','ATL-atlas-merino-tee-STD',59000,2,118000),
		($4,$2,$5,'Atlas Tech Hoodie','ATL-atlas-tech-hoodie-STD',140000,1,140000)`,
		line1ID, orderID, tee, line2ID, hoodie)

	mustExec(ctx, pool, `INSERT INTO order_events (id, order_id, from_status, to_status, note, actor_id, created_at)
		VALUES
		($1,$2,NULL,'created','Checkout completed',NULL,now() - interval '2 days'),
		($3,$2,'created','processing','Payment captured automatically',NULL,now() - interval '47 hours'),
		($4,$2,'processing','packed','Packed at Primary DC',$5,now() - interval '30 hours'),
		($6,$2,'packed','shipped','Carrier label created',$5,now() - interval '6 hours')`,
		uuid.New(), orderID, uuid.New(), uuid.New(), adminID, uuid.New())

	mustExec(ctx, pool, `INSERT INTO payments (id, order_id, idempotency_key, kind, amount, currency, status, created_at)
		VALUES ($1,$2,'seed-demo-order-charge','charge',232200,'MXN','succeeded',now() - interval '47 hours')
		ON CONFLICT (idempotency_key) DO UPDATE
		SET amount = EXCLUDED.amount, currency = EXCLUDED.currency, status = EXCLUDED.status`,
		paymentID, orderID)

	mustExec(ctx, pool, `INSERT INTO fraud_scores (order_id, score, level, signals, created_at)
		VALUES ($1,0.672,'medium',
			'[
				{"code":"velocity_window","weight":18,"detail":"Two checkout attempts within the same hour"},
				{"code":"address_distance","weight":12,"detail":"Shipping region differs from billing history"},
				{"code":"trusted_account","weight":-10,"detail":"Customer has prior successful orders"}
			]',
			now() - interval '46 hours')
		ON CONFLICT (order_id) DO UPDATE SET
			score = EXCLUDED.score, level = EXCLUDED.level, signals = EXCLUDED.signals, created_at = EXCLUDED.created_at`,
		orderID)

	mustExec(ctx, pool, `INSERT INTO return_requests
		(id, order_id, status, reason, refund_amount, currency, approved_by, created_at, updated_at)
		VALUES ($1,$2,'approved','Size exchange requested',59000,'MXN',$3,now() - interval '8 hours',now() - interval '7 hours')
		ON CONFLICT (id) DO UPDATE SET
			status = EXCLUDED.status, reason = EXCLUDED.reason, refund_amount = EXCLUDED.refund_amount,
			currency = EXCLUDED.currency, approved_by = EXCLUDED.approved_by, updated_at = EXCLUDED.updated_at`,
		returnID, orderID, adminID)
	mustExec(ctx, pool, `INSERT INTO return_lines (id, return_id, order_line_id, qty, restock)
		VALUES ($1,$2,$3,1,true)`,
		returnLineID, returnID, line1ID)

	mustExec(ctx, pool, `UPDATE inventory_levels SET on_hand = 118 WHERE sku_id = $1 AND warehouse_id = $2`, tee, warehouseID)
	mustExec(ctx, pool, `UPDATE inventory_levels SET on_hand = 59 WHERE sku_id = $1 AND warehouse_id = $2`, hoodie, warehouseID)

	mustExec(ctx, pool, `INSERT INTO inventory_ledger (id, sku_id, warehouse_id, qty_delta, reason, ref_type, ref_id, actor_id, created_at)
		VALUES
		($1,$2,$3,-2,'sale','order',$4,NULL,now() - interval '2 days'),
		($5,$6,$3,-1,'sale','order',$4,NULL,now() - interval '2 days')`,
		uuid.New(), tee, warehouseID, orderID, uuid.New(), hoodie)

	mustExec(ctx, pool, `INSERT INTO audit_log (id, actor_id, action, entity_type, entity_id, metadata, created_at)
		VALUES
		($1,$2,'order.placed','order',$3,'{"source":"seed","total":232200}',now() - interval '2 days'),
		($4,$5,'fraud.scored','order',$3,'{"source":"seed","level":"medium"}',now() - interval '46 hours'),
		($6,$5,'order.state_changed','order',$3,'{"from":"packed","to":"shipped"}',now() - interval '6 hours'),
		($7,$5,'return.approved','return',$8,'{"source":"seed"}',now() - interval '7 hours')`,
		uuid.New(), customerID, orderID, uuid.New(), adminID, uuid.New(), uuid.New(), returnID)
}
