ALTER TABLE checkout_sessions DROP COLUMN IF EXISTS lines;
-- note: re-adding NOT NULL on cart_id is omitted (data-dependent) on rollback.
