.PHONY: help up down logs migrate-up migrate-down keys api-run worker-run web-run test lint

# Connecting from the host (psql, local `go run`).
DB_URL ?= postgres://lumara:lumara@localhost:5432/lumara?sslmode=disable

# Connecting from inside the compose network, where Postgres resolves by
# service name. Kept as its own variable rather than rewritten from DB_URL:
# Make's `$(VAR:pattern=replacement)` drops whatever `%` matched unless the
# replacement also contains `%`, which silently truncated this URL to
# "postgres://lumara:lumara@postgres" — no port, no database, and no
# sslmode=disable, so every migration failed with "SSL is not enabled".
COMPOSE_DB_URL ?= postgres://lumara:lumara@postgres:5432/lumara?sslmode=disable

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

up: ## Bring up the stack (postgres, redis, api, worker, web)
	docker compose up -d --build

down: ## Tear down the stack
	docker compose down

logs: ## Tail logs for all services
	docker compose logs -f --tail=100

migrate-up: ## Apply DB migrations
	docker compose --profile tools run --rm migrate \
		-path /migrations \
		-database "$(COMPOSE_DB_URL)" up

migrate-down: ## Rollback one migration
	docker compose --profile tools run --rm migrate \
		-path /migrations \
		-database "$(COMPOSE_DB_URL)" down 1

migrate-version: ## Show the current migration version
	docker compose --profile tools run --rm migrate \
		-path /migrations \
		-database "$(COMPOSE_DB_URL)" version

keys: ## Generate dev JWT keypair into infra/secrets
	mkdir -p infra/secrets
	openssl genrsa -out infra/secrets/jwt_private.pem 2048
	openssl rsa -in infra/secrets/jwt_private.pem -pubout -out infra/secrets/jwt_public.pem
	@echo "Generated infra/secrets/jwt_{private,public}.pem"

api-run: ## Run the API locally (needs Go + env loaded)
	cd apps/api && go run ./cmd/api

worker-run: ## Run the worker locally
	cd apps/worker && go run ./cmd/worker

web-run: ## Run the web app locally
	cd apps/web && npm run dev

test: ## Run all Go tests
	cd apps/api && go test ./... -race
	cd apps/worker && go test ./... -race
	cd packages/shared-go && go test ./... -race

lint: ## Lint Go + JS
	cd apps/api && go vet ./...
	cd apps/worker && go vet ./...
	cd packages/shared-go && go vet ./...
	cd apps/web && npm run lint
