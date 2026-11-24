SHELL := /bin/bash
.PHONY: up down logs migrate spike test lint build run-api run-worker tidy ci help

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?##' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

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

tidy: ## go mod tidy
	go mod tidy

test: ## Run unit tests (no Docker required)
	go test ./... -count=1

lint: ## Run go vet + gofmt check
	go vet ./...
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	@echo "lint ok"

spike: ## Run M0 spike (SPIKE_MODE=mock by default)
	@mkdir -p .tmp/spike
	SPIKE_MODE=$${SPIKE_MODE:-mock} go run ./cmd/factory-spike

run-api: build ## Run factory-api locally
	./bin/factory-api

run-worker: build ## Run Temporal worker locally
	./bin/factory-worker

ci: tidy lint test build spike ## Local CI parity
