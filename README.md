# Atlas Commerce

A commerce **operating system**: a premium public storefront and an internal
realtime Command Center, sharing one Go modular-monolith backend.

> **Status: all 9 phases complete — backend + both UIs build & test green.**
> - **Phase 0 — Foundation:** architecture, full DB schema, API contracts, Docker/CI,
>   and the Inventory reservation engine wired end-to-end (oversell-safe, auto-release).
> - **Phase 1 — Identity & RBAC:** JWT RS256 + refresh-token rotation + revocable
>   sessions, bcrypt, policy-based RBAC middleware, login/register/refresh/logout, and a
>   persisted event-driven **audit** subscriber.
> - **Phase 2 — Catalog & Search:** products/variants/SKUs/categories/brands, batched
>   read models with availability projected from inventory, Meilisearch indexing port.
> - **Phase 3 — Cart & Checkout:** checkout sessions that reserve oversell-safe stock
>   through an inventory port, coupon application, auto-release on expiry.
> - **Phase 4 — Orders & Fulfillment:** order placement saga (commit stock → record
>   payment → create order → close checkout), an immutable timeline, an FSM-guarded
>   transition command, hosted Stripe Checkout with signed webhook fulfillment, and a
>   mock idempotent fallback for local demos.
> - **Phase 5 — Promotions, Returns, Fraud:** coupon admin CRUD; a returns queue and workflow
>   (request → approve/reject → refund + restock); and an event-driven fraud scorer that
>   assesses every placed order. Audit now records order/return events too.
> - **Phase 6 — Realtime & Analytics:** a WebSocket hub fanning out 8 domain-event
>   topics to the Command Center, plus executive analytics read models (CQRS).
> - **Phase 7 — Storefront UI:** Home, Product Listing/Search, Product Detail, Cart,
>   Checkout, Login, Register, Account, Order Tracking, Wishlist.
> - **Phase 8 — Admin Command Center UI:** realtime Live dashboard, Analytics, Orders +
>   fulfillment console, product publishing/editing, inventory transfers, Fraud, Returns,
>   Promotions, and append-only Audit history.
> - **Phase 9 — Hardening:** seed command, frontend + backend test suites, `tsc` lint
>   gate, loading/empty/error states throughout. Both apps build for production.
>
> **Demo logins (after `make seed`):** `admin@atlas.dev / atlas12345` (super admin) ·
> `customer@atlas.dev / customer123` · coupon `WELCOME10`.
>
> See [`ARCHITECTURE.md`](./ARCHITECTURE.md) for the full 9-phase plan.

## Monorepo layout

```
apps/storefront   React 19 + Vite — customer storefront (Apple/Stripe/Linear feel)
apps/admin        React 19 + Vite — Command Center (Stripe/Datadog/Shopify feel)
services/api      Go + Gin modular monolith (Clean Architecture / DDD)
packages/types    Shared DTOs (generated from docs/openapi.yaml)
packages/ui       Design system (shadcn/ui-style, light/dark, a11y)
packages/utils    Money, formatting, helpers
packages/config   Shared tsconfig + Tailwind preset
docs/openapi.yaml The API contract — single source of truth for types
```

## Prerequisites

- Docker + Docker Compose
- Go ≥ 1.25, Node ≥ 20, pnpm ≥ 9 (for local dev outside containers)
- `openssl`, `golang-migrate` (for keys + migrations)

## Quick start

```bash
cp .env.example .env
make keys                 # generate RS256 JWT keypair into ./secrets
make up                   # postgres + redis + meilisearch + api (docker compose)
make migrate              # apply DB migrations  (ATLAS_DB_DSN from .env)

# frontend
pnpm install
pnpm dev:storefront       # http://localhost:5173
pnpm dev:admin            # http://localhost:5174
```

API health check: `curl localhost:8080/healthz`

## Testing

```bash
make api-test             # Go unit + integration (cd services/api && go test ./...)
make web-test             # pnpm -r test (vitest)
pnpm test:e2e             # Playwright portfolio flows (requires the API + seeded DB)
```

The inventory engine ships with unit tests proving **no oversell under concurrency**
and **automatic release of expired reservations** (`services/api/internal/modules/inventory/app/service_test.go`).
The Playwright suite covers the visible cross-app portfolio flow: operator login and
operations consoles plus customer login and real order-history rendering.

## Stripe Checkout

Stripe is optional. Without `ATLAS_STRIPE_SECRET_KEY` the app keeps its instant
mock payment flow, which is useful for local demos and tests. To redirect the
browser to hosted Checkout, set a rotated Stripe test secret and restart the API.
To confirm paid orders automatically, also configure webhook signing:

```bash
# Obtain the webhook signing secret:
stripe listen --forward-to localhost:8080/api/v1/webhooks/stripe

# Copy the emitted whsec_... value into ATLAS_STRIPE_WEBHOOK_SECRET in .env.
# Restart the API after changing environment variables.
```

The browser is redirected to Stripe's hosted page. A signed
`checkout.session.completed` webhook places the order and commits the inventory
reservation. Hosted Checkout does not need a Stripe publishable key in the browser;
that key is only needed if the UI later moves to Elements or Embedded Checkout.
Never commit `.env` or Stripe secret keys.

## Supabase Auth

Supabase Auth is optional: the native Atlas email/password flow remains available
as a demo fallback. To use Supabase as the primary storefront login and accept its
session JWTs on protected API routes, configure these values and restart both apps:

```bash
VITE_SUPABASE_URL=https://your-project.supabase.co
VITE_SUPABASE_PUBLISHABLE_KEY=sb_publishable_...
ATLAS_SUPABASE_URL=https://your-project.supabase.co
```

Keep phone auth disabled if the storefront only needs email/password. A successful
Supabase sign-in provisions a local Atlas customer on first protected API call.

## Regenerating shared types

```bash
make types                # openapi-typescript docs/openapi.yaml -> packages/types/src/api.ts
```

## Deployment

The simplest portfolio deploy is the all-in-one Railway setup:

- `/` serves the storefront.
- `/admin` serves the Command Center.
- `/api/v1` serves the Go API.
- Railway Postgres provides the database.

See [`docs/railway.md`](./docs/railway.md) for exact steps.

For split hosting/CDN topology, see [`docs/deployment.md`](./docs/deployment.md).

## Architecture in one paragraph

One Go binary, internally split into bounded contexts (`identity`, `catalog`,
`inventory`, `orders`, `payments`, `promotions`, `returns`, `fraud`, `analytics`, `audit`,
`realtime`). Each context is layered `transport → app → domain ← infra`; the domain
depends on nothing. Cross-context communication is **domain events** over an in-process
bus (audit, realtime, fraud, analytics, and low-stock alerts are all subscribers).
Reads for heavy screens use CQRS read models. Full detail in
[`ARCHITECTURE.md`](./ARCHITECTURE.md).
