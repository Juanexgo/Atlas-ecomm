ALTER TABLE inventory_transfers
  DROP COLUMN IF EXISTS received_at,
  DROP COLUMN IF EXISTS updated_at;

ALTER TABLE return_requests
  DROP COLUMN IF EXISTS currency;
