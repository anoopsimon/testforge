APP_NAME=testforge
BASE_URL?=http://localhost:8089
ENABLE_PERSISTENCE?=false
.DEFAULT_GOAL := help

.PHONY: run test test-system tidy build docker-up docker-down \
	infra-up infra-down infra-ps infra-logs infra-health infra-restart help

help: ## Show available commands
	@echo "Available commands:"
	@awk 'BEGIN {FS = ":.*## "}; /^[a-zA-Z0-9_-]+:.*## / {printf "  %-14s %s\n", $$1, $$2}' Makefile

run: ## Run TestForge locally
	go run ./cmd/testforge

test: ## Run unit/integration tests
	go test ./...

test-system: ## Run system tests (requires running infra)
	go test -tags=system ./tests/system -v

tidy: ## Tidy go modules
	go mod tidy

build: ## Build binary to ./bin/testforge
	go build -o bin/$(APP_NAME) ./cmd/testforge

infra-up: ## Start docker infra (detached); set ENABLE_PERSISTENCE=true to enable history
	ENABLE_PERSISTENCE=$(ENABLE_PERSISTENCE) docker compose up --build -d

infra-down: ## Stop docker infra
	docker compose down

infra-ps: ## Show docker compose services
	docker compose ps

infra-logs: ## Follow docker compose logs
	docker compose logs -f --tail=100

infra-health: ## Check /healthz and /readyz (BASE_URL override supported)
	@echo "Checking $(BASE_URL)/healthz"
	@curl -fsS $(BASE_URL)/healthz && echo
	@echo "Checking $(BASE_URL)/readyz"
	@curl -fsS $(BASE_URL)/readyz && echo

infra-restart: infra-down infra-up ## Restart docker infra

docker-up: ## Alias for infra-up
	$(MAKE) infra-up

docker-down: ## Alias for infra-down
	$(MAKE) infra-down
