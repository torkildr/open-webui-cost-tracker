# AGENTS.md

Guidance for AI agents and humans working in this repository.

## What this project is

A read-only usage/cost dashboard for Open WebUI. It reads the Open WebUI
Postgres database (`chat_message` table), aggregates tokens and `usage.cost` in
SQL, and serves JSON plus an embedded Svelte/ECharts SPA from a single Go
binary.

Start here: **[spec/README.md](spec/README.md)**.

## Required reading

Read the relevant spec before changing code. The specs are the source of truth
for behavior and design intent.

| If you are changing...                        | Read first                                              |
| --------------------------------------------- | ------------------------------------------------------- |
| Anything at all                               | [spec/README.md](spec/README.md)                        |
| Request flow, middleware, build/image         | [spec/architecture.md](spec/architecture.md)            |
| SQL, `usage` parsing, grouping                | [spec/data-model.md](spec/data-model.md)                |
| Endpoints, params, JSON shapes                | [spec/api.md](spec/api.md)                              |
| Dashboard, charts, client state               | [spec/frontend.md](spec/frontend.md)                    |
| Environment variables, auth                   | [spec/configuration.md](spec/configuration.md)          |
| Open WebUI sidebar link / `loader.js`         | [spec/integration.md](spec/integration.md)              |
| "Why is it like this?"                        | [spec/decisions.md](spec/decisions.md)                  |

## Keeping docs up to date (required)

The spec must not drift from the code. As part of any change:

- **Behavior change** → update the matching spec file(s) in `spec/`.
- **Config/API/schema change** → update `spec/configuration.md` / `spec/api.md`
  / `spec/data-model.md` and the mirrored TypeScript types in
  `web/src/lib/api.ts`.
- **Design change** (new dependency, changed data source, auth model, image
  strategy, …) → update or add an entry in `spec/decisions.md`. Record context,
  decision, rationale, and consequences. If a decision is reversed, add a new
  entry that supersedes the old one; do not delete history.
- **New limitation or follow-up** → add it to "Open questions" in
  `spec/decisions.md` and, if user-visible, to the spec file it affects.

Update the docs in the same change as the code. A code-only change that makes
the spec wrong is incomplete.

## Repository map

| Path                       | Contents                                                        |
| -------------------------- | --------------------------------------------------------------- |
| `main.go`                  | Entry point, `//go:embed all:web/dist`, startup retry, shutdown. |
| `internal/config/`         | Env var parsing and defaults.                                   |
| `internal/store/`          | pgx pool; all SQL, types, and aggregation.                      |
| `internal/api/`            | Router, middleware, handlers, JSON helpers.                     |
| `web/`                     | Svelte 5 + Vite + ECharts SPA; builds to `web/dist`.            |
| `dev/`                     | Dev-only: API dev image, air config, mock DB init scripts.      |
| `compose.dev.yaml`         | Dev stack: mock Postgres, API (air), Vite.                      |
| `spec/`                    | Design documentation.                                           |
| `Dockerfile`               | Multi-stage: node → golang → distroless/static.                 |
| `docker-compose.yaml`      | Production-like: run the image against a real Open WebUI DB.   |
| `.github/workflows/`       | CI: `make test`, multi-arch image build, push to GHCR (D32).    |

## Build and verify

**Build in Docker (or Podman).** The host toolchain is not guaranteed; do not assume `go`
or `node` are installed. The `Makefile` picks `docker` or `podman`
automatically. The image build (which runs `svelte-check` and `go vet`) is
the authoritative verification.

```sh
make dev      # mock DB + live-reload API + Vite (compose.dev.yaml)
make check    # go vet + svelte-check in containers
make test     # Go (incl. SQL against the mock Postgres) + Vitest
make image    # production image
make upgrade  # bump Go modules + npm packages to latest; then check/test/image
make seed / reset / psql   # mock data, see README
```

Use the mock DB to verify SQL changes against the edge cases in
`mock.seed()`; extend the seed when adding a new case the SQL must handle.

### Tests

`make test` runs everything in containers (see
[spec/decisions.md](spec/decisions.md#d20-test-strategy)):

| Suite | Location | Notes |
| ----- | -------- | ----- |
| Go unit | `internal/*/*_test.go` | Standard library only; HTTP via `httptest`, SPA via `fstest.MapFS`, no database. |
| Go SQL | `internal/store/store_test.go` | Real Postgres. Needs `TEST_DATABASE_URL` (a role that may `CREATE DATABASE`); creates and drops a throwaway database, loads `dev/db/initdb/01-02` and `internal/store/testdata/fixtures.sql`. Skipped when unset. |
| Frontend | `web/src/**/*.test.ts` | Vitest in Node (no DOM). Keep logic in `.ts` modules so it is testable. |

The image build runs Go unit tests (SQL tests skip there) and Vitest, so a
passing `make image` means those passed.

- Every bug fix gets a regression test where feasible.
- SQL changes: add or adjust a fixture row in `testdata/fixtures.sql` and
  assert the exact expected aggregate; keep expected values derivable by hand
  from the fixtures.
- Browser behavior (routing, legend, view switching) has no automated
  coverage yet; verify manually (Playwright is an open question).

## Conventions

- **Go**: standard library first. New dependencies need a decision-log entry.
  Keep SQL in `internal/store/`; keep env parsing in `internal/config/`.
  Handlers stay thin.
- **SQL**: Postgres only. Extract `usage` fields defensively
  (`json_typeof(...) = 'number'`) and cast sums explicitly. The shared CTE in
  `internal/store/store.go` is the single extraction point — extend it there.
- **API**: JSON error bodies are `{"error": "..."}`. Keep Go structs in
  `internal/store/` and the mirrored TS interfaces in `web/src/lib/api.ts`
  aligned when either changes.
- **Frontend**: Svelte 5 runes (`$state`, `$derived`, `$props`, `$effect`).
  Import ECharts from `echarts/core` and register only the modules used, to
  keep the bundle small. Style with Tailwind following Open WebUI's admin
  Analytics conventions (see `spec/frontend.md#design-language`); check new UI
  in both light and dark. Keep all URLs relative so `BASE_PATH` keeps working.
- **Auth**: never implement credential handling. Auth is delegated to an
  upstream proxy via `AUTH_HEADER`; the tracker checks presence, resolves the
  identity to an Open WebUI user, and scopes all usage data to that user
  (D33). Do not expose the service on a public interface without a proxy.
- **Secrets**: never commit `.env` or real DSNs. Use `.env.example` for
  documentation.
- **Comments**: keep to a minimum, ideally one line, and only where they
  explain non-obvious intent, contracts, or schema assumptions. Anything that
  needs more than a line or two belongs in `spec/`, with at most a pointer
  from the code.

## Quick facts

- Source table: `chat_message` (`role='assistant'`, `usage IS NOT NULL`,
  `created_at` in epoch seconds).
- Cost: `usage.cost` in USD; missing cost counts as `0` while tokens still
  count.
- Backend port: `:8080` (`LISTEN_ADDR`). Health: `GET /api/health`.
- Main endpoint: `GET /api/usage?from=&to=&groupBy=model|user|day`.
- Per-chat data is only exposed as a distribution (`GET /api/chat-distribution`);
  never add an endpoint or grouping that lists individual chats.
- Runtime image: `distroless/static-debian13:nonroot`, no shell.
