# Deploy All-In-One To Railway

This repo is ready for a single Railway service:

- `/` serves the storefront.
- `/admin` serves the Command Center.
- `/api/v1` serves the Go API.
- `/readyz` is the Railway healthcheck.
- Postgres runs as a Railway database service in the same project.

## 1. Push To GitHub

Create a new GitHub repository and push this project.

Do not commit `.env`, `secrets/`, `dist/`, `node_modules/`, or local hidden tool folders.
The repo ignore files already exclude them.

## 2. Create Railway Project

1. Open Railway.
2. New Project.
3. Deploy from GitHub repo.
4. Pick this repository.
5. Railway should detect the root `Dockerfile`.

The included `railway.json` sets the Dockerfile builder and `/readyz` healthcheck.

## 3. Add Postgres

Inside the same Railway project:

1. Add service.
2. Database.
3. PostgreSQL.

Copy the public or private connection string into the app service as:

```bash
ATLAS_DB_DSN=${{Postgres.DATABASE_URL}}
```

If Railway exposes the variable under a different name in your dashboard, use that
exact reference. The final value must be a Postgres URL.

## 4. App Variables

Minimum variables for the app service:

```bash
ATLAS_DB_DSN=${{Postgres.DATABASE_URL}}
ATLAS_ENV=production
ATLAS_AUTO_MIGRATE=true
ATLAS_AUTO_SEED=true
ATLAS_MEILI_HOST=
```

Recommended once you have your domain:

```bash
ATLAS_STOREFRONT_URL=https://yourdomain.com
ATLAS_CORS_ORIGINS=https://yourdomain.com
```

JWT keys are optional for the first demo deploy. If you do not provide them, the API
generates an ephemeral keypair on boot. For stable sessions after restarts, add:

```bash
ATLAS_JWT_PRIVATE_KEY_PEM="-----BEGIN PRIVATE KEY-----..."
ATLAS_JWT_PUBLIC_KEY_PEM="-----BEGIN PUBLIC KEY-----..."
```

Generate local keys with:

```bash
make keys
```

Then paste the contents of `secrets/jwt_private.pem` and `secrets/jwt_public.pem`
into Railway variables.

Optional Stripe:

```bash
ATLAS_STRIPE_SECRET_KEY=sk_live_or_test_...
ATLAS_STRIPE_WEBHOOK_SECRET=whsec_...
ATLAS_STRIPE_INSTALLMENTS_ENABLED=true
```

Webhook URL:

```text
https://yourdomain.com/api/v1/webhooks/stripe
```

## 5. Domain

In the Railway app service:

1. Settings.
2. Networking.
3. Custom Domain.
4. Add your domain, for example `yourdomain.com`.
5. Add the DNS record Railway gives you at your domain provider.

After DNS is active:

- Storefront: `https://yourdomain.com`
- Admin: `https://yourdomain.com/admin`
- API health: `https://yourdomain.com/readyz`

Demo logins after auto seed:

```text
admin@atlas.dev / atlas12345
customer@atlas.dev / customer123
coupon: WELCOME10
```

## 6. If Deploy Fails

- Check Railway logs first.
- If `/readyz` fails, confirm `ATLAS_DB_DSN`.
- If login fails after a restart, set stable JWT PEM variables.
- If products are empty, keep `ATLAS_AUTO_SEED=true` for the first deploy.
- If Stripe redirects to the wrong place, set `ATLAS_STOREFRONT_URL`.
