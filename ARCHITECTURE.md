# Atlas Commerce — Architecture

> A commerce operating system: a public storefront and an internal Command Center
> sharing one Go modular-monolith backend.

This document is the source of truth for *how* the system is built and *why*. It is
written to be read by an engineer joining the team on day one.

---

## 1. Guiding principles

1. **Modular monolith first, microservices never (until forced).** One deployable Go
   binary, internally split into bounded contexts with hard boundaries. We get DDD
   isolation without distributed-systems tax. Each module can later be extracted to a
   service because it only talks to others through a published interface + domain events.
2. **The domain is sacred.** Business rules live in `domain/`, depend on *nothing*
   (no Gin, no SQL, no JSON tags). Everything else is plumbing pointing inward
   (Clean Architecture / Hexagonal).
3. **Make illegal states unrepresentable.** Money is integer minor units. Stock movements
   are append-only ledger rows, never `UPDATE qty = qty - 1`. Order state is a typed FSM.
4. **Read and write paths are allowed to diverge (CQRS where useful).** Command handlers
   enforce invariants through aggregates; heavy read screens (analytics, command center,
   product listing) use purpose-built read models / projections, not the write aggregates.
5. **Everything important emits a domain event.** Audit, the realtime Command Center,
   fraud scoring, and low-stock alerts are all *subscribers*, never inline coupling.

---

## 2. The two applications, one backend

```
                         ┌─────────────────────────────────────────┐
   Customers ───────────▶│  apps/storefront   (React 19 + Vite)     │
                         └───────────────────┬─────────────────────┘
                                             │  REST + WS (/storefront/*)
                         ┌───────────────────┴─────────────────────┐
   Ops teams ───────────▶│  apps/admin        (React 19 + Vite)     │
                         └───────────────────┬─────────────────────┘
                                             │  REST + WS (/admin/*)
                         ┌───────────────────▼─────────────────────┐
                         │  services/api  (Go modular monolith)     │
                         │  Gin · DI container · domain modules      │
                         └──┬─────────┬─────────┬─────────┬─────────┘
                            │         │         │         │
                       Postgres    Redis   Meilisearch   (WS hub, in-proc)
```

- **Storefront** and **Admin** are independent SPAs but share `packages/types`
  (the single TypeScript definition of every DTO, generated from the OpenAPI contract)
  and `packages/ui` (the design system). They never duplicate a domain type.
- One backend, two route trees: `/api/v1/storefront/**` and `/api/v1/admin/**`, each with
  its own middleware chain and RBAC policy. Same modules underneath.

---

## 3. Bounded contexts (the domains)

Each is a folder under `services/api/internal/modules/<context>` and owns its tables.
Cross-context reads go through a published interface; cross-context writes go through
**domain events** only. No module imports another module's `domain` or `infra` package.

| Context | Owns | Core invariants |
|---|---|---|
| **identity** | users, roles, sessions, refresh tokens | RBAC; a session maps to exactly one user; refresh rotation |
| **catalog** | products, variants, SKUs, categories, brands, images, prices | a SKU belongs to one variant; price has currency + minor units |
| **inventory** | stock ledger, reservations, warehouses, transfers, adjustments | stock is a ledger; available = on_hand − reserved; reservations expire |
| **pricing/promotions** | coupons, discount rules, expirations | a coupon application is idempotent per order; never negative total |
| **cart** | carts, cart lines, checkout sessions | a checkout session holds reservations with a TTL |
| **orders** | orders, order lines, fulfillment, shipments, timeline | order is an FSM; lines are immutable after `placed` |
| **returns** | return requests, approvals, refunds | refund ≤ captured amount; return restocks via inventory event |
| **payments** (mock gateway) | charges, captures, refunds | append-only; idempotency keys |
| **fraud** | risk scores, signals, flags | every placed order gets exactly one score |
| **analytics** | read projections for executive dashboard | eventually consistent read models |
| **audit** | append-only audit log | written only via event subscription, never deleted |
| **realtime** | WebSocket hub, channels, presence | fan-out of domain events to authorized subscribers |

### The crown jewel: Inventory reservation lifecycle

```
 add to checkout            checkout placed             checkout TTL elapses
        │                          │                            │
        ▼                          ▼                            ▼
   RESERVE stock  ──────▶   COMMIT (reserved→on_hand−)  OR   RELEASE (reserved→0)
   (status=held,                  on order paid              by background sweeper
    expires_at=+15m)
```

- `inventory_ledger` is append-only: `(sku_id, warehouse_id, qty_delta, reason, ref)`.
  `on_hand` is `SUM(qty_delta)`; we keep a `inventory_levels` row as a maintained cache
  with optimistic concurrency (`version`).
- `reservations` rows have `status ∈ {held, committed, released, expired}` and `expires_at`.
- `available_to_sell = on_hand − Σ(held reservations)`. Computed, never stored stale.
- A Redis-locked **sweeper** (every 30s) expires `held` reservations past `expires_at` and
  emits `inventory.reservation_expired` → stock returns to available automatically.
- All mutations happen inside a single DB transaction with row-level locking
  (`SELECT … FOR UPDATE`) on `inventory_levels` to prevent oversell under concurrency.

---

## 4. Layering inside a module (Clean Architecture)

```
modules/inventory/
  domain/      ← entities, value objects, domain events, repository INTERFACES, errors.
               ← Pure Go. No imports of gin/sql/redis. This is the business.
  app/         ← use cases / command + query handlers. Orchestrates domain + ports.
               ← Defines DTOs (input/output). Transactions live here.
  infra/       ← adapters: Postgres repository impls, Redis, Meili. Implements domain ports.
  transport/   ← Gin handlers (HTTP) + WS. Maps HTTP ↔ DTO. Validation. Zero business logic.
  module.go    ← wires the module: builds repos→services→handlers, registers routes & events.
```

Dependency rule: `transport → app → domain ← infra`. Arrows point inward; `domain`
depends on no one. `infra` depends on `domain` (it implements its interfaces).

**Repository pattern:** `domain` declares `type ReservationRepository interface {…}`.
`infra` provides `postgresReservationRepo`. `app` receives the interface via DI → trivially
mockable in unit tests.

**Service layer:** `app` services hold use-case logic and own the transaction boundary.

**CQRS:** commands return IDs/acks; queries hit read models. e.g. the Command Center and
analytics read from projections updated by event subscribers, never from write aggregates.

---

## 5. Dependency injection

A hand-rolled composition root (`cmd/api/main.go` → `internal/platform/container`).
No magic framework. Order: load config → open Postgres/Redis/Meili → build event bus →
build platform services (auth, logger) → for each module call `module.New(deps)` which
returns its router-registration func and event subscriptions. Explicit, greppable, testable.

---

## 6. Event-driven architecture

- **In-process event bus** (`platform/events`): synchronous-by-default with an async
  worker pool option per subscriber. Events are typed Go structs implementing `DomainEvent`.
- Publishers: domain services after a successful commit (transactional outbox table
  `event_outbox` guarantees at-least-once; a relay drains it → bus → subscribers).
- Subscribers: **audit** (persists), **realtime** (WS fan-out), **fraud** (scores orders),
  **analytics** (updates projections), **inventory** (low-stock alerts).
- This is why adding "notify Slack on fraud > 0.8" later is a 20-line subscriber, not a
  refactor.

Key events: `order.placed`, `order.state_changed`, `inventory.reserved`,
`inventory.reservation_expired`, `inventory.level_changed`, `fraud.scored`,
`return.requested`, `auth.login`, `audit.*`.

---

## 7. Authentication & RBAC

- **JWT access token** (15 min, RS256) + **refresh token** (7 days, opaque, hashed in DB,
  rotated on use, revocable). Access token carries `sub`, `role`, `session_id`.
- Refresh stored as `sessions` rows → enables "secure sessions" + remote logout + audit.
- **RBAC** is policy-based: `(role, resource, action)` checked in middleware and re-checked
  in the app layer for sensitive commands. Roles:
  `super_admin > operations_manager > warehouse_manager > store_manager > customer_support`
  and `customer` (storefront only). Permissions defined in `platform/auth/policy.go`.
- Storefront uses the same identity module; customers simply have the `customer` role and
  can only reach `/storefront/**`.

---

## 8. Data, money, and concurrency conventions

- **IDs**: UUID v7 (time-sortable) for all PKs.
- **Money**: stored as `BIGINT` minor units + `currency CHAR(3)`. Never float.
- **Timestamps**: `TIMESTAMPTZ`, UTC. `created_at`/`updated_at` everywhere.
- **Soft delete** only where the domain needs it (catalog); ledgers/audit are append-only.
- **Optimistic concurrency** via `version` columns on mutable aggregates.
- **Migrations**: plain SQL, forward-only, numbered, run by `golang-migrate`.

---

## 9. Frontend architecture (both apps)

- **TanStack Router** (file/route based, type-safe) for routing + loaders.
- **TanStack Query** owns all server state (caching, retries, optimistic updates).
- **Zustand** owns *only* client/UI state (cart drawer open, theme, command-center filters).
  Server data never lives in Zustand.
- **packages/types**: DTOs generated from `docs/openapi.yaml` → one source of truth.
- **packages/ui**: shadcn/ui-based design system, Tailwind tokens, light/dark, a11y.
- WebSocket client → pushes into the TanStack Query cache (`queryClient.setQueryData`) so
  realtime and fetched data share one store. No second source of truth.
- Storefront aesthetic: Apple/Stripe/Linear. Admin aesthetic: Stripe/Datadog/Shopify.

---

## 10. Quality & DevOps

- **Go**: `testify` unit tests on `domain` + `app` (mocked repos); integration tests on
  `infra` against a throwaway Postgres (testcontainers / dockerized in CI).
- **Frontend**: Vitest + Testing Library; component states (loading/empty/error) are
  first-class and tested.
- **CI** (GitHub Actions): lint → unit → build → integration (compose up deps) → docker build.
- **Local**: `docker compose up` brings Postgres, Redis, Meilisearch, API, and both web apps.

---

## 11. Build phases (delivery plan)

- **Phase 0 — Foundation (this commit):** architecture, monorepo scaffold, full DB schema,
  API contracts (OpenAPI), Docker/compose, CI, platform layer + **inventory module wired
  end-to-end** as the reference implementation.
- **Phase 1 — Identity & RBAC:** auth, sessions, refresh, middleware, audit subscriber.
- **Phase 2 — Catalog + Search:** products/variants/SKUs/categories/brands, Meili indexing.
- **Phase 3 — Cart & Checkout:** cart, checkout sessions wired to the inventory engine.
- **Phase 4 — Orders & Fulfillment:** order FSM, timeline, shipments, payments (mock).
- **Phase 5 — Promotions, Returns, Fraud.**
- **Phase 6 — Realtime Command Center + Analytics projections.**
- **Phase 7 — Storefront UI.**
- **Phase 8 — Admin Command Center UI.**
- **Phase 9 — Hardening: tests, a11y, perf, deployment docs.**

Each phase: explain decisions → implement → you review.
