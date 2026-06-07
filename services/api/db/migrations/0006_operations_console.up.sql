ALTER TABLE return_requests
  ADD COLUMN IF NOT EXISTS currency CHAR(3) NOT NULL DEFAULT 'USD';

ALTER TABLE inventory_transfers
  ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  ADD COLUMN IF NOT EXISTS received_at TIMESTAMPTZ;

INSERT INTO warehouses (id, name, code)
VALUES (gen_random_uuid(), 'West Coast DC', 'WEST-1')
ON CONFLICT (code) DO NOTHING;

INSERT INTO inventory_levels (sku_id, warehouse_id, on_hand, reorder_point)
SELECT s.id, w.id, 0, 5
FROM skus s
CROSS JOIN warehouses w
WHERE w.code = 'WEST-1'
ON CONFLICT (sku_id, warehouse_id) DO NOTHING;
