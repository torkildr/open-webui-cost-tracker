# Everything runs in containers; no host Go/Node toolchain is required.
# Uses Docker if available, otherwise Podman. Override with ENGINE=podman.
ENGINE  ?= $(shell command -v docker >/dev/null 2>&1 && echo docker || echo podman)
DEV     := $(ENGINE) compose -f compose.dev.yaml
PSQL    := $(DEV) exec db psql -U openwebui -d openwebui
IMAGE   ?= owui-cost-tracker:latest

# mock.seed() parameters for `make seed`.
DAYS    ?= 90
USERS   ?= 12
PER_DAY ?= 120

.DEFAULT_GOAL := help

help: ## Show targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

dev: ## Start the dev stack (mock DB, live-reload API, Vite) in the foreground
	$(DEV) up --build

up: ## Start the dev stack in the background
	$(DEV) up --build -d

down: ## Stop the dev stack (keeps data)
	$(DEV) down

logs: ## Follow dev stack logs
	$(DEV) logs -f

psql: ## Open psql against the mock DB
	$(PSQL)

seed: ## Append generated data: make seed DAYS=30 USERS=5 PER_DAY=200
	$(PSQL) -c "SELECT mock.seed(p_days => $(DAYS), p_users => $(USERS), p_per_day => $(PER_DAY)) AS assistant_messages;"

reset: ## Empty all tables in the mock DB
	$(PSQL) -c "SELECT mock.reset();"

reseed: reset seed ## Empty the mock DB and seed it again

nuke: ## Remove the dev stack and all its volumes (DB is re-initialized on next start)
	$(DEV) down -v

check: ## go vet + svelte-check, in containers
	$(DEV) run --rm --no-deps api go vet ./...
	$(DEV) run --rm --no-deps web sh -c '[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund; npm run check'

test: ## go test, in a container
	$(DEV) run --rm --no-deps api go test ./...

image: ## Build the production image
	$(ENGINE) build -t $(IMAGE) .

.PHONY: help dev up down logs psql seed reset reseed nuke check test image
