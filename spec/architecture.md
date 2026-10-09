# Architecture

## Components

```
┌──────────┐     ┌──────────────┐     ┌────────────────────┐     ┌──────────────────┐
│ Browser  │ ──▶ │ Auth proxy   │ ──▶ │ Cost Tracker (Go)  │ ──▶ │ Open WebUI       │
│ (SPA)    │     │ (SSO, basic) │     │ HTTP + embedded UI │     │ Postgres         │
└──────────┘     └──────────────┘     └────────────────────┘     └──────────────────┘
                                            read-only SQL
```

| Component      | Location                     | Responsibility                                                     |
| -------------- | ---------------------------- | ------------------------------------------------------------------ |
| HTTP server    | `main.go`, `internal/api`    | Routing, middleware, JSON encoding, SPA serving.                   |
| Store          | `internal/store/store.go`    | Connection pool and all SQL aggregation.                           |
| Config         | `internal/config/config.go`  | Environment parsing and defaults.                                  |
| Frontend       | `web/` (Svelte + Vite)       | Dashboard UI, chart rendering, fetch calls. Built to `web/dist`.   |
| Embedded assets | `//go:embed all:web/dist`   | The built SPA is compiled into the binary; no separate asset hosting. |

The application is a **single static binary**. It has no caches, queues, cron
jobs, or background workers. Every HTTP request performs its own bounded,
read-only query.

## Request flow (backend)

Middleware is composed in `internal/api/server.go` as:

```
recoverPanic( logRequests( withTimeout( authHeader( mux ) ) ) )
```

Execution order per request, outermost first:

1. **recoverPanic** — converts panics into `500 {"error":"internal error"}`.
2. **logRequests** — structured access log (`method`, `path`, `status`,
   `duration`, `user`) and captures the status code.
3. **withTimeout** — wraps the request context with `QUERY_TIMEOUT`
   (default `30s`), bounding DB work.
4. **authHeader** — if `AUTH_HEADER` is configured, requires it and stores its
   value in the request context for logging. This is the *only* auth check.
5. **mux** — Go 1.22 `http.ServeMux` with method-aware patterns.

## Request flow (data)

1. The SPA calls `GET /api/usage` with `from`, `to`, `groupBy`, and optionally
   `interval`, `tz`, `limit`.
2. `parseRange` resolves the time range and validates the IANA timezone.
3. `Store.Breakdown` runs one aggregate query for the breakdown rows.
4. `Store.Summary` runs one aggregate query for range totals.
5. `Store.Timeseries` runs one bucketed query (skipped for `groupBy=chat`).
6. `limitSeries` folds all but the top-N highest-cost series into `other`.
7. The combined payload is encoded as JSON.

### SQL shape

All three queries share a CTE (`store.go:usageCTE`) that:

- filters `chat_message` to `role = 'assistant'` and `usage IS NOT NULL`;
- filters `created_at BETWEEN $1 AND $2` (epoch seconds);
- projects `input_tokens`, `output_tokens`, `total_tokens`, and `cost` as
  typed numerics using `json_typeof(...) = 'number'` guards with
  provider-alias fallbacks.

Aggregation then happens entirely in Postgres. The only data transformed in Go
is the top-N time-series folding.

Why SQL aggregation: the `chat_message` table can be large and the relevant
indexes (`chat_message_model_created_idx`, `chat_message_user_created_idx`,
`chat_message.created_at`) make filtered scans cheap. Pulling rows into Go to
sum them would transfer far more data for no benefit.

## Build pipeline

The `Dockerfile` is a three-stage build:

```
node:22-alpine      ──▶ npm ci && npm run build        → /app/dist
golang:1.23-alpine  ──▶ go mod tidy && go build        → /out/tracker
distroless/static   ──▶ COPY tracker, ENTRYPOINT       → runtime image (~20 MB)
```

Key details:

- The frontend must be built **before** the Go step because
  `//go:embed all:web/dist` requires the directory to contain files. A
  `web/dist/.gitkeep` placeholder keeps `go build` working before the first
  frontend build; Vite's `emptyOutDir` removes it on real builds.
- The backend stage runs `go mod tidy` with `GOFLAGS=-mod=mod`, so `go.sum` is
  regenerated during the build and no vendored modules are required.
- `CGO_ENABLED=0` plus pure-Go `pgx` yields a static binary.
- `time/tzdata` is imported so `time.LoadLocation` works without OS tzdata.
- The runtime image runs as the distroless `nonroot` user.

**Project convention: build and verify in Docker**, not with a host toolchain.
The host may not have Go/Node installed.

```sh
docker build -t owui-cost-tracker:latest .
docker compose up --build
```

## Database access

- `pgxpool` with `MaxConns=8`, `MinConns=1`, `MaxConnLifetime=1h`.
- The DSN is taken verbatim from `DATABASE_URL`.
- At startup the process retries the connection every 2 s for up to 60 s to
  tolerate `depends_on` startup ordering in compose; then it exits non-zero.
- The service never issues `INSERT`, `UPDATE`, or `DELETE`. Enforce this with a
  read-only Postgres role if your environment allows it (see
  [configuration.md](configuration.md)).

## Failure behavior

| Failure                          | Behavior                                                     |
| -------------------------------- | ------------------------------------------------------------ |
| DB unreachable at startup        | Retry 30×, then log and exit non-zero.                       |
| DB unreachable at runtime        | `/api/health` returns `503`; data endpoints return `500`.    |
| Invalid query parameter          | `400` with `{"error":"..."}`.                                |
| Missing auth header (when enforced) | `401` with `{"error":"missing auth header X-..."}`.       |
| Query exceeds `QUERY_TIMEOUT`    | Request context cancels; `500` from the handler.             |
| Panic                            | Recovered, logged, `500`.                                    |
