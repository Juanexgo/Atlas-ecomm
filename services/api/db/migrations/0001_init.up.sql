-- Atlas Commerce — initial schema
-- Conventions: UUIDv7 PKs (generated app-side), money = BIGINT minor units + CHAR(3) currency,
-- TIMESTAMPTZ UTC, append-only ledgers/audit, version columns for optimistic concurrency.

CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "citext";

-- =====================================================================
-- IDENTITY
-- =====================================================================
CREATE TYPE user_role AS ENUM (
  'super_admin','operations_manager','warehouse_manager',
  'store_manager','customer_support','customer'
);

CREATE TABLE users (
  id              UUID PRIMARY KEY,
  email           CITEXT UNIQUE NOT NULL,
  password_hash   TEXT NOT NULL,
  full_name       TEXT NOT NULL,
  role            user_role NOT NULL DEFAULT 'customer',
  is_active       BOOLEAN NOT NULL DEFAULT true,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Secure sessions: one row per refresh token (rotated on use, revocable).
CREATE TABLE sessions (
  id                 UUID PRIMARY KEY,
  user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  refresh_token_hash TEXT NOT NULL,            -- sha256 of opaque token
  user_agent         TEXT,
  ip                 INET,
  expires_at         TIMESTAMPTZ NOT NULL,
  revoked_at         TIMESTAMPTZ,
  created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_used_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sessions_user ON sessions(user_id) WHERE revoked_at IS NULL;

-- =====================================================================
-- CATALOG
-- =====================================================================
CREATE TABLE brands (
  id          UUID PRIMARY KEY,
  name        TEXT NOT NULL,
  slug        TEXT UNIQUE NOT NULL,
  logo_url    TEXT,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE categories (
  id          UUID PRIMARY KEY,
  parent_id   UUID REFERENCES categories(id) ON DELETE SET NULL,
  name        TEXT NOT NULL,
  slug        TEXT UNIQUE NOT NULL,
  position    INT NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE products (
  id           UUID PRIMARY KEY,
  brand_id     UUID REFERENCES brands(id) ON DELETE SET NULL,
  category_id  UUID REFERENCES categories(id) ON DELETE SET NULL,
  title        TEXT NOT NULL,
  slug         TEXT UNIQUE NOT NULL,
  description  TEXT NOT NULL DEFAULT '',
  status       TEXT NOT NULL DEFAULT 'draft', -- draft|active|archived
  version      INT NOT NULL DEFAULT 1,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at   TIMESTAMPTZ
);
CREATE INDEX idx_products_category ON products(category_id) WHERE deleted_at IS NULL;

CREATE TABLE product_variants (
  id           UUID PRIMARY KEY,
  product_id   UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  title        TEXT NOT NULL,                  -- e.g. "Black / L"
  attributes   JSONB NOT NULL DEFAULT '{}',    -- {"color":"black","size":"L"}
  position     INT NOT NULL DEFAULT 0,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE skus (
  id              UUID PRIMARY KEY,
  variant_id      UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
  code            TEXT UNIQUE NOT NULL,        -- the SKU string
  barcode         TEXT,
  price_amount    BIGINT NOT NULL,             -- minor units
  price_currency  CHAR(3) NOT NULL DEFAULT 'USD',
  compare_at      BIGINT,                      -- "was" price for discounts
  weight_grams    INT NOT NULL DEFAULT 0,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE product_images (
  id           UUID PRIMARY KEY,
  product_id   UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  variant_id   UUID REFERENCES product_variants(id) ON DELETE CASCADE,
  url          TEXT NOT NULL,
  alt          TEXT NOT NULL DEFAULT '',
  position     INT NOT NULL DEFAULT 0
);

-- =====================================================================
-- INVENTORY  (the reservation engine)
-- =====================================================================
CREATE TABLE warehouses (
  id          UUID PRIMARY KEY,
  name        TEXT NOT NULL,
  code        TEXT UNIQUE NOT NULL,
  address     JSONB NOT NULL DEFAULT '{}',
  is_active   BOOLEAN NOT NULL DEFAULT true,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Maintained cache of on-hand per (sku, warehouse). version = optimistic lock.
CREATE TABLE inventory_levels (
  sku_id        UUID NOT NULL REFERENCES skus(id) ON DELETE CASCADE,
  warehouse_id  UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
  on_hand       INT NOT NULL DEFAULT 0,        -- physical units present
  reorder_point INT NOT NULL DEFAULT 0,        -- low-stock threshold
  version       INT NOT NULL DEFAULT 0,
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (sku_id, warehouse_id),
  CHECK (on_hand >= 0)
);

-- Append-only source of truth for every physical movement.
CREATE TABLE inventory_ledger (
  id            UUID PRIMARY KEY,
  sku_id        UUID NOT NULL REFERENCES skus(id),
  warehouse_id  UUID NOT NULL REFERENCES warehouses(id),
  qty_delta     INT NOT NULL,                  -- +receipt / -shipment / ±adjustment
  reason        TEXT NOT NULL,                 -- receipt|adjustment|sale|return|transfer_in|transfer_out
  ref_type      TEXT,                          -- order|transfer|adjustment|...
  ref_id        UUID,
  actor_id      UUID REFERENCES users(id),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_ledger_sku_wh ON inventory_ledger(sku_id, warehouse_id);

CREATE TYPE reservation_status AS ENUM ('held','committed','released','expired');

-- A hold against available stock during checkout. available = on_hand - SUM(held qty).
CREATE TABLE reservations (
  id            UUID PRIMARY KEY,
  sku_id        UUID NOT NULL REFERENCES skus(id),
  warehouse_id  UUID NOT NULL REFERENCES warehouses(id),
  qty           INT NOT NULL CHECK (qty > 0),
  status        reservation_status NOT NULL DEFAULT 'held',
  ref_type      TEXT NOT NULL,                 -- checkout_session|order
  ref_id        UUID NOT NULL,
  expires_at    TIMESTAMPTZ NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  resolved_at   TIMESTAMPTZ
);
CREATE INDEX idx_reservations_held_expiry ON reservations(expires_at) WHERE status = 'held';
CREATE INDEX idx_reservations_ref ON reservations(ref_type, ref_id);

CREATE TABLE inventory_transfers (
  id              UUID PRIMARY KEY,
  from_warehouse  UUID NOT NULL REFERENCES warehouses(id),
  to_warehouse    UUID NOT NULL REFERENCES warehouses(id),
  status          TEXT NOT NULL DEFAULT 'requested', -- requested|in_transit|received|cancelled
  created_by      UUID REFERENCES users(id),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (from_warehouse <> to_warehouse)
);
CREATE TABLE inventory_transfer_lines (
  id            UUID PRIMARY KEY,
  transfer_id   UUID NOT NULL REFERENCES inventory_transfers(id) ON DELETE CASCADE,
  sku_id        UUID NOT NULL REFERENCES skus(id),
  qty           INT NOT NULL CHECK (qty > 0)
);

-- =====================================================================
-- PROMOTIONS
-- =====================================================================
CREATE TYPE discount_kind AS ENUM ('percentage','fixed');
CREATE TABLE coupons (
  id              UUID PRIMARY KEY,
  code            CITEXT UNIQUE NOT NULL,
  kind            discount_kind NOT NULL,
  value           BIGINT NOT NULL,             -- percent (0-100) OR minor units
  currency        CHAR(3),                     -- for fixed
  min_subtotal    BIGINT NOT NULL DEFAULT 0,
  max_redemptions INT,
  redeemed_count  INT NOT NULL DEFAULT 0,
  starts_at       TIMESTAMPTZ,
  expires_at      TIMESTAMPTZ,
  is_active       BOOLEAN NOT NULL DEFAULT true,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =====================================================================
-- CART & CHECKOUT
-- =====================================================================
CREATE TABLE carts (
  id          UUID PRIMARY KEY,
  user_id     UUID REFERENCES users(id) ON DELETE CASCADE, -- null = guest
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE cart_lines (
  id        UUID PRIMARY KEY,
  cart_id   UUID NOT NULL REFERENCES carts(id) ON DELETE CASCADE,
  sku_id    UUID NOT NULL REFERENCES skus(id),
  qty       INT NOT NULL CHECK (qty > 0),
  UNIQUE (cart_id, sku_id)
);

CREATE TABLE checkout_sessions (
  id            UUID PRIMARY KEY,
  cart_id       UUID NOT NULL REFERENCES carts(id),
  user_id       UUID REFERENCES users(id),
  status        TEXT NOT NULL DEFAULT 'open', -- open|completed|expired|cancelled
  coupon_id     UUID REFERENCES coupons(id),
  subtotal      BIGINT NOT NULL DEFAULT 0,
  discount      BIGINT NOT NULL DEFAULT 0,
  total         BIGINT NOT NULL DEFAULT 0,
  currency      CHAR(3) NOT NULL DEFAULT 'USD',
  expires_at    TIMESTAMPTZ NOT NULL,         -- reservations released after this
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =====================================================================
-- ORDERS & FULFILLMENT
-- =====================================================================
CREATE TYPE order_status AS ENUM
  ('created','processing','packed','shipped','delivered','returned','cancelled');

CREATE TABLE orders (
  id            UUID PRIMARY KEY,
  number        TEXT UNIQUE NOT NULL,          -- human-friendly e.g. ATL-10042
  user_id       UUID REFERENCES users(id),
  status        order_status NOT NULL DEFAULT 'created',
  subtotal      BIGINT NOT NULL,
  discount      BIGINT NOT NULL DEFAULT 0,
  shipping      BIGINT NOT NULL DEFAULT 0,
  tax           BIGINT NOT NULL DEFAULT 0,
  total         BIGINT NOT NULL,
  currency      CHAR(3) NOT NULL DEFAULT 'USD',
  coupon_id     UUID REFERENCES coupons(id),
  shipping_addr JSONB NOT NULL DEFAULT '{}',
  version       INT NOT NULL DEFAULT 1,
  placed_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_orders_user ON orders(user_id);
CREATE INDEX idx_orders_status ON orders(status);

CREATE TABLE order_lines (
  id            UUID PRIMARY KEY,
  order_id      UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  sku_id        UUID NOT NULL REFERENCES skus(id),
  title_snapshot TEXT NOT NULL,                -- denormalized at placement
  sku_snapshot  TEXT NOT NULL,
  unit_price    BIGINT NOT NULL,
  qty           INT NOT NULL CHECK (qty > 0),
  line_total    BIGINT NOT NULL
);

-- Immutable timeline / state history.
CREATE TABLE order_events (
  id          UUID PRIMARY KEY,
  order_id    UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  from_status order_status,
  to_status   order_status NOT NULL,
  note        TEXT,
  actor_id    UUID REFERENCES users(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_order_events_order ON order_events(order_id, created_at);

CREATE TABLE shipments (
  id            UUID PRIMARY KEY,
  order_id      UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  warehouse_id  UUID REFERENCES warehouses(id),
  carrier       TEXT,
  tracking_no   TEXT,
  status        TEXT NOT NULL DEFAULT 'pending',
  shipped_at    TIMESTAMPTZ,
  delivered_at  TIMESTAMPTZ
);

-- =====================================================================
-- PAYMENTS (mock gateway, append-only)
-- =====================================================================
CREATE TABLE payments (
  id              UUID PRIMARY KEY,
  order_id        UUID NOT NULL REFERENCES orders(id),
  idempotency_key TEXT UNIQUE NOT NULL,
  kind            TEXT NOT NULL,               -- charge|capture|refund
  amount          BIGINT NOT NULL,
  currency        CHAR(3) NOT NULL DEFAULT 'USD',
  status          TEXT NOT NULL,               -- pending|succeeded|failed
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =====================================================================
-- RETURNS
-- =====================================================================
CREATE TYPE return_status AS ENUM ('requested','approved','rejected','refunded','closed');
CREATE TABLE return_requests (
  id            UUID PRIMARY KEY,
  order_id      UUID NOT NULL REFERENCES orders(id),
  status        return_status NOT NULL DEFAULT 'requested',
  reason        TEXT NOT NULL,
  refund_amount BIGINT NOT NULL DEFAULT 0,
  approved_by   UUID REFERENCES users(id),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE return_lines (
  id            UUID PRIMARY KEY,
  return_id     UUID NOT NULL REFERENCES return_requests(id) ON DELETE CASCADE,
  order_line_id UUID NOT NULL REFERENCES order_lines(id),
  qty           INT NOT NULL CHECK (qty > 0),
  restock       BOOLEAN NOT NULL DEFAULT true
);

-- =====================================================================
-- FRAUD
-- =====================================================================
CREATE TABLE fraud_scores (
  order_id    UUID PRIMARY KEY REFERENCES orders(id) ON DELETE CASCADE,
  score       NUMERIC(4,3) NOT NULL,           -- 0.000 - 1.000
  level       TEXT NOT NULL,                   -- low|medium|high
  signals     JSONB NOT NULL DEFAULT '[]',     -- [{code, weight, detail}]
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_fraud_level ON fraud_scores(level);

-- =====================================================================
-- REVIEWS
-- =====================================================================
CREATE TABLE reviews (
  id          UUID PRIMARY KEY,
  product_id  UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  user_id     UUID NOT NULL REFERENCES users(id),
  rating      INT NOT NULL CHECK (rating BETWEEN 1 AND 5),
  title       TEXT,
  body        TEXT NOT NULL DEFAULT '',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (product_id, user_id)
);

CREATE TABLE wishlists (
  user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  product_id  UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, product_id)
);

-- =====================================================================
-- AUDIT  (append-only, written via event subscription only)
-- =====================================================================
CREATE TABLE audit_log (
  id          UUID PRIMARY KEY,
  actor_id    UUID REFERENCES users(id),
  action      TEXT NOT NULL,                   -- e.g. order.shipped, inventory.adjusted
  entity_type TEXT NOT NULL,
  entity_id   UUID,
  metadata    JSONB NOT NULL DEFAULT '{}',
  ip          INET,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_entity ON audit_log(entity_type, entity_id);
CREATE INDEX idx_audit_actor ON audit_log(actor_id, created_at);

-- =====================================================================
-- TRANSACTIONAL OUTBOX  (at-least-once domain event delivery)
-- =====================================================================
CREATE TABLE event_outbox (
  id           UUID PRIMARY KEY,
  topic        TEXT NOT NULL,
  payload      JSONB NOT NULL,
  published_at TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_outbox_unpublished ON event_outbox(created_at) WHERE published_at IS NULL;
