# Atlas Commerce Deployment

This project deploys as three production surfaces:

- `services/api`: Go API container.
- `apps/storefront`: static Vite build.
- `apps/admin`: static Vite build.

## Recommended First Production Topology

- API: Fly.io or Render using `services/api/Dockerfile`.
- Database: Neon or Supabase Postgres.
- Storefront: Vercel, Cloudflare Pages, or Netlify.
- Admin: a second static site on the same provider.
- Search: Meilisearch Cloud only when richer catalog search is needed.

Redis is present in the local Compose file, but the API does not currently depend on
it at runtime. Do not add a paid Redis service until code starts using it.

## API

Build:

```bash
docker build -t atlas/api ./services/api
```

Required environment:

```bash
ATLAS_ENV=production
ATLAS_DB_DSN=postgres://USER:PASSWORD@HOST:5432/DB?sslmode=require
ATLAS_CORS_ORIGINS=https://shop.example.com,https://admin.example.com
ATLAS_STOREFRONT_URL=https://shop.example.com
ATLAS_JWT_PRIVATE_KEY_PATH=/run/secrets/jwt_private.pem
ATLAS_JWT_PUBLIC_KEY_PATH=/run/secrets/jwt_public.pem
```

Optional environment:

```bash
ATLAS_STRIPE_SECRET_KEY=sk_live_...
ATLAS_STRIPE_WEBHOOK_SECRET=whsec_...
ATLAS_STRIPE_INSTALLMENTS_ENABLED=true
ATLAS_MEILI_HOST=https://...
ATLAS_MEILI_KEY=...
ATLAS_SUPABASE_URL=https://your-project.supabase.co
```

The API honors `PORT` when `ATLAS_HTTP_ADDR` is not set, which works on most
managed container hosts. Health endpoints:

- `GET /healthz`: process is up.
- `GET /readyz`: process can reach Postgres.

Run migrations before each API release:

```bash
migrate -path services/api/db/migrations -database "$ATLAS_DB_DSN" up
```

Seed staging/demo data only in non-production databases:

```bash
cd services/api
ATLAS_DB_DSN="$ATLAS_DB_DSN" go run ./cmd/seed
```

## Storefront

Build:

```bash
VITE_API_BASE_URL=https://api.example.com/api/v1 \
VITE_WS_URL=wss://api.example.com/api/v1/ws \
pnpm --filter @atlas/storefront build
```

Static output:

```text
apps/storefront/dist
```

## Admin

Build:

```bash
VITE_API_BASE_URL=https://api.example.com/api/v1 \
VITE_WS_URL=wss://api.example.com/api/v1/ws \
pnpm --filter @atlas/admin build
```

Static output:

```text
apps/admin/dist
```

Both apps include SPA rewrites for Vercel and `_redirects` for static hosts that
support Netlify-style redirects.

## Stripe Webhook

Production endpoint:

```text
https://api.example.com/api/v1/webhooks/stripe
```

Use the dashboard webhook signing secret as `ATLAS_STRIPE_WEBHOOK_SECRET`.

## Release Checklist

1. Build and test locally: `pnpm build`, `go test ./...`.
2. Run migrations against the target DB.
3. Set API secrets in the host secret manager.
4. Deploy API and confirm `/readyz`.
5. Deploy storefront and admin with production `VITE_*` URLs.
6. Confirm browser CORS, login, checkout, webhook, admin orders, and WebSocket feed.
