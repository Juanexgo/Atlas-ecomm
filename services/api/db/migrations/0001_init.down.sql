DROP TABLE IF EXISTS event_outbox, audit_log, wishlists, reviews, fraud_scores,
  return_lines, return_requests, payments, shipments, order_events, order_lines, orders,
  checkout_sessions, cart_lines, carts, coupons, inventory_transfer_lines,
  inventory_transfers, reservations, inventory_ledger, inventory_levels, warehouses,
  product_images, skus, product_variants, products, categories, brands, sessions, users
  CASCADE;

DROP TYPE IF EXISTS return_status, order_status, reservation_status, discount_kind, user_role CASCADE;
