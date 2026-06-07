-- Checkout sessions accept line items directly (the client cart), so cart_id is
-- optional, and we snapshot the priced lines as JSONB for the session lifetime.
ALTER TABLE checkout_sessions ALTER COLUMN cart_id DROP NOT NULL;
ALTER TABLE checkout_sessions ADD COLUMN IF NOT EXISTS lines JSONB NOT NULL DEFAULT '[]';
