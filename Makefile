SHELL := /bin/bash
.PHONY: up down logs migrate spike test lint build run-api run-worker tidy ci help mcp-install mcp-build mcp-test acceptance exit-bar kill-all backup bootstrap sandbox setup

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?##' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

setup: ## Prompt for secrets and write .env without printing them
	go run ./cmd/factory setup

bootstrap: ## Copy .env.example, check Docker, print the three required secrets
	bash scripts/bootstrap.sh

sandbox: ## Build the sandbox image with Semgrep, gitleaks, OSV-Scanner, and Trivy
	docker build -f deploy/sandbox/Dockerfile -t $${FACTORY_SANDBOX_IMAGE:-factory-sandbox:dev} .

up: ## Start Compose stack (Postgres, MinIO, LiteLLM, Temporal)
	docker compose up -d postgres minio minio-init litellm temporal temporal-ui
	@echo "Waiting for Postgres..."
	@until docker compose exec -T postgres pg_isready -U $${POSTGRES_USER:-factory} >/dev/null 2>&1; do sleep 1; done
	@$(MAKE) migrate
	@echo "Stack is up. Temporal UI: http://localhost:8088"

down: ## Stop Compose stack
	docker compose --profile full down -v

logs: ## Tail Compose logs
	docker compose logs -f --tail=200

migrate: ## Apply Postgres migrations
	go run ./cmd/factory-api --migrate-only

build: ## Build API, worker, CLI, spike binaries
	mkdir -p bin
	go build -o bin/factory-api ./cmd/factory-api
	go build -o bin/factory-worker ./cmd/factory-worker
	go build -o bin/factory ./cmd/factory
	go build -o bin/factory-spike ./cmd/factory-spike
	go build -o bin/factory-runner ./cmd/factory-runner

tidy: ## go mod tidy
	go mod tidy

test: ## Run unit tests (no Docker / no live GitHub required)
	go test ./... -count=1
	@$(MAKE) mcp-test

lint: ## Run go vet + gofmt + MCP typecheck
	go vet ./...
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	@$(MAKE) mcp-install
	cd services/mcp-server && npm run lint
	@echo "lint ok"

spike: ## Run M0 spike (SPIKE_MODE=mock by default)
	@mkdir -p .tmp/spike
	SPIKE_MODE=$${SPIKE_MODE:-mock} go run ./cmd/factory-spike

run-api: build ## Run factory-api locally
	./bin/factory-api

run-worker: build ## Run Temporal worker locally
	./bin/factory-worker

runner-fixture: ## M3 pipeline with fake sandbox (no Docker, no GitHub push)
	FACTORY_SANDBOX=fake go run ./cmd/factory-runner --sandbox fake --task fixture --adapter claude-code --title "fixture"

mcp-install: ## npm install for MCP server
	cd services/mcp-server && npm install --no-fund --no-audit

mcp-build: mcp-install ## Build MCP server
	cd services/mcp-server && npm run build

mcp-test: mcp-install ## Test MCP server
	cd services/mcp-server && npm test

acceptance: ## Offline MVP exit bar
	go test ./internal/ops/ ./internal/exitbar/ -count=1

exit-bar: ## Print the MVP exit bar
	go run ./cmd/factory-exit

kill-all: ## Engage the global kill switch on a running API
	curl -sf -X POST \
	  -H "Authorization: Bearer $${FACTORY_TOKEN:-$${FACTORY_ADMIN_TOKEN:-dev-admin-token-change-me}}" \
	  -H "Content-Type: application/json" \
	  -d '{"scope":"global","reason":"make kill-all","actor":"make"}' \
	  "$${FACTORY_URL:-http://127.0.0.1:8080}/v1/controls/kill"

backup: ## Write a fake backup manifest (no Postgres or MinIO required)
	mkdir -p .tmp/backup
	go test ./internal/ops/ -count=1 -run TestBackupDrillMeetsTargets

ci: tidy lint test build spike mcp-build exit-bar ## Local CI parity
