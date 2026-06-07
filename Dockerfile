# syntax=docker/dockerfile:1

FROM node:20-alpine AS web-build
WORKDIR /src
RUN corepack enable

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/storefront/package.json apps/storefront/package.json
COPY apps/admin/package.json apps/admin/package.json
COPY packages/types/package.json packages/types/package.json
COPY packages/ui/package.json packages/ui/package.json
COPY packages/utils/package.json packages/utils/package.json
COPY packages/config/package.json packages/config/package.json
RUN pnpm install --frozen-lockfile

COPY apps apps
COPY packages packages
COPY docs docs
RUN pnpm --filter @atlas/storefront build
RUN ATLAS_ADMIN_BASE=/admin/ pnpm --filter @atlas/admin build

FROM golang:1.25-alpine AS api-build
WORKDIR /src
COPY services/api/go.mod services/api/go.sum ./
RUN go mod download
COPY services/api ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=api-build /out/api /app/api
COPY --from=api-build /src/db/migrations /app/db/migrations
COPY --from=web-build /src/apps/storefront/dist /app/public/storefront
COPY --from=web-build /src/apps/admin/dist /app/public/admin

ENV ATLAS_ENV=production
ENV ATLAS_AUTO_MIGRATE=true
ENV ATLAS_AUTO_SEED=true
ENV ATLAS_MIGRATIONS_PATH=/app/db/migrations
ENV ATLAS_STOREFRONT_DIST=/app/public/storefront
ENV ATLAS_ADMIN_DIST=/app/public/admin
ENV ATLAS_MEILI_HOST=

EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/api"]
