.PHONY: help up down logs keys migrate seed api-test web-test types

help:
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n",$$1,$$2}'

up: ## Start full local stack (db, redis, meili, api)
	docker compose up -d --build

down: ## Stop the stack
	docker compose down

logs: ## Tail api logs
	docker compose logs -f api

keys: ## Generate RS256 keypair for JWT signing
	mkdir -p secrets
	openssl genpkey -algorithm RSA -out secrets/jwt_private.pem -pkeyopt rsa_keygen_bits:2048
	openssl rsa -in secrets/jwt_private.pem -pubout -out secrets/jwt_public.pem

migrate: ## Run DB migrations (requires golang-migrate)
	migrate -path services/api/db/migrations -database "$(ATLAS_DB_DSN)" up

seed: ## Seed demo data
	cd services/api && go run ./cmd/seed

api-test: ## Run backend tests
	cd services/api && go test ./...

web-test: ## Run frontend tests
	pnpm -r test

types: ## Regenerate TS types from the OpenAPI contract
	pnpm types:gen
