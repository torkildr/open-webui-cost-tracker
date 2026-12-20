ENGINE  ?= $(shell command -v docker >/dev/null 2>&1 && echo docker || echo podman)
SUDO    ?= $(shell [ "$(ENGINE)" = docker ] && [ -S /var/run/docker.sock ] && [ ! -w /var/run/docker.sock ] && command -v sudo)
CONTAINER = $(SUDO) $(ENGINE)
DEV     := $(CONTAINER) compose -f compose.dev.yaml
PSQL    := $(DEV) exec db psql -U openwebui -d openwebui
IMAGE   ?= owui-cost-tracker:latest
REMOTE  ?= origin
GHCR_REPO ?= $(shell git remote get-url $(REMOTE) 2>/dev/null | sed -E -e 's#^git@[^:]+:##' -e 's#^ssh://[^/]+/##' -e 's#^https?://[^/]+/##' -e 's#\.git$$##' | tr '[:upper:]' '[:lower:]')
RELEASE_IMAGE ?= $(if $(GHCR_REPO),ghcr.io/$(GHCR_REPO),)
RELEASE_SHA ?= sha-$(shell git rev-parse --short=7 HEAD 2>/dev/null)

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

mock-sql: ## Reapply dev/db/initdb/01-schema.sql and 02-mock.sql (adds new tables, updates helpers)
	cat dev/db/initdb/01-schema.sql dev/db/initdb/02-mock.sql | $(DEV) exec -T -e PGOPTIONS=-cclient_min_messages=warning db psql -q -v ON_ERROR_STOP=1 -U openwebui -d openwebui

reseed: mock-sql reset seed ## Reapply mock helpers, empty the mock DB, seed it again

nuke: ## Remove the dev stack and all its volumes (DB is re-initialized on next start)
	$(DEV) down -v

check: ## go vet + svelte-check, in containers
	$(DEV) run --rm --no-deps api go vet ./...
	$(DEV) run --rm --no-deps web sh -c '[ node_modules/.package-lock.json -nt package-lock.json ] || npm install --no-audit --no-fund; npm run check'

TEST_DB := postgresql://openwebui:password@db:5432/openwebui

test: ## All tests in containers: Go (SQL against the mock Postgres) + frontend
	$(DEV) up -d --wait db
	$(DEV) run --rm -e TEST_DATABASE_URL=$(TEST_DB) api go test -count=1 ./...
	$(DEV) run --rm --no-deps web sh -c '[ node_modules/.package-lock.json -nt package-lock.json ] || npm install --no-audit --no-fund; npm test'

upgrade: ## Bump Go modules and npm packages to their latest versions
	$(DEV) run --rm --no-deps api sh -c 'go get -u ./... && go mod tidy'
	$(DEV) run --rm --no-deps -T web sh -s < dev/npm-upgrade.sh

# Podman's default OCI image format drops HEALTHCHECK; use the Docker format.
image: ## Build the production image
	$(CONTAINER) build $(if $(filter podman,$(ENGINE)),--format docker) -t $(IMAGE) .

release: ## Build locally with GHCR tags derived from the Git remote (does not push)
	@test -n "$(RELEASE_IMAGE)" || { echo "could not derive owner/repo from Git remote '$(REMOTE)'" >&2; exit 1; }
	$(CONTAINER) build $(if $(filter podman,$(ENGINE)),--format docker) -t $(RELEASE_IMAGE):latest -t $(RELEASE_IMAGE):$(RELEASE_SHA) .

.PHONY: help dev up down logs psql seed reset mock-sql reseed nuke check test upgrade image release
