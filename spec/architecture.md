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
read-only query (sessions are forced read-only; see configuration.md).

## Request flow (backend)

Middleware is composed in `internal/api/server.go` as:

```
recoverPanic( logRequests( withTimeout( authHeader( base( mux ) ) ) ) )
```

Execution order per request, outermost first:

1. **recoverPanic** — converts panics into `500 {"error":"internal error"}`.
2. **logRequests** — structured access log (`method`, `path`, `status`,
   `duration`, `user`) and captures the status code. Successful
   `/api/health` probes are not logged; failing ones are.
3. **withTimeout** — wraps the request context with `QUERY_TIMEOUT`
   (default `30s`), bounding DB work.
4. **authHeader** — if `AUTH_HEADER` is configured, requires it (except for
   `/api/health`). `logRequests` reads the same header directly for the
   `user` field.
5. **base** — only when `BASE_PATH` is set: an outer `ServeMux` that strips
   the prefix (`http.StripPrefix`), redirects the bare prefix to its trailing
   slash form, and `404`s everything else. Logging sees the full path.
6. **mux** — Go 1.22 `http.ServeMux` with method-aware patterns. The data
   endpoints are wrapped in `resolveScope`, which maps the identity to an
   Open WebUI user (`403` when it maps to none), checks direct membership in
   the Open WebUI `cost` group, and puts the enforced scope in the request
   context; `parseRange` applies it to the `user` filter and rejects any other
   `user` with `403` unless the caller belongs to `cost` (D34). `meta`, `me`
   and `model-image` are not scoped.

## Request flow (data)

1. The SPA calls `GET /api/usage` with `from`, `to`, `groupBy`, and optionally
   `interval`, `tz`, `limit`.
2. `parseRange` resolves the time range and validates the IANA timezone.
3. `Store.Breakdown` runs one aggregate query for the breakdown rows.
4. `Store.Summary` runs one aggregate query for range totals.
5. `Store.Timeseries` runs one bucketed query.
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
node:24-alpine      ──▶ npm ci && check && test && build            → /app/dist
golang:1.27-alpine  ──▶ go mod download && vet && test && build     → /out/tracker
distroless/static   ──▶ COPY tracker, ENTRYPOINT                     → runtime image (~15 MB)
```

Key details:

- The frontend must be built **before** the Go step because
  `//go:embed all:web/dist` requires the directory to contain files. A
  `web/dist/.gitkeep` placeholder keeps `go build` working before the first
  frontend build; Vite's `emptyOutDir` removes it on real builds.
- The backend stage builds with `GOFLAGS=-mod=readonly` against the committed
  `go.sum`; dependencies are downloaded in a separate cached layer. A stale
  `go.sum` fails the build instead of being silently rewritten.
- The node and golang stages run on `$BUILDPLATFORM`; only `go build` is
  cross-compiled via `TARGETOS`/`TARGETARCH`. Building `--platform linux/amd64`
  on an arm64 host therefore needs no emulation.
- Only `main.go`, `internal/`, and the built `web/dist` enter the Go stage, so
  doc or config edits do not invalidate the Go build layers. npm, Go module,
  and Go build caches use `RUN --mount=type=cache`.
- `svelte-check`, Vitest, `go vet`, and Go tests run as part of the image
  build (SQL tests skip without a database; `make test` runs them), so a passing
  build is the verification gate.
- `CGO_ENABLED=0` plus pure-Go `pgx` yields a static binary.
- `time/tzdata` is imported so `time.LoadLocation` works without OS tzdata.
- The runtime image runs as the distroless `nonroot` user.
- `HEALTHCHECK CMD ["/tracker", "healthcheck"]`: the binary doubles as its
  own probe, since distroless has no shell or HTTP client (D22).

**Project convention: build and verify in Docker**, not with a host toolchain.
The host may not have Go/Node installed.

```sh
make image        # docker/podman build -t owui-cost-tracker:latest .
make release      # local ghcr.io/<owner>/<repo>:latest + sha-<short>; no push
make check        # go vet + svelte-check in the dev containers
make upgrade      # go get -u + go mod tidy; dev/npm-upgrade.sh bumps each npm package to @latest
```

`make upgrade` reverts and reports any npm bump that leaves an invalid tree
(`npm ls`, e.g. a peer-dependency conflict). Base images and tool pins
(`Dockerfile`, `compose.dev.yaml`, `dev/api.Dockerfile`) are not touched.
`make release` derives the GHCR owner/repository from the selected Git remote
(`origin` by default), and locally builds the same `latest` and short-SHA tags
used by CI; it does not publish them.

### CI

`.github/workflows/image.yml` (D32) runs `make test`, then
`docker buildx build --platform linux/amd64,linux/arm64`. Pushes to `main` and
`v*` tags publish to `ghcr.io/<owner>/<repo>`; pull requests build only. No
QEMU is needed: the final stage only copies the cross-compiled binary.

## Production topology

One container: the static binary serves `/api/*` and the embedded SPA. No
sidecars, no separate asset server. `docker-compose.yaml` runs that image
against an existing Open WebUI database.

## Development stack

`compose.dev.yaml` (driven by the `Makefile`) runs three containers; nothing
needs to be installed on the host besides Docker or Podman. The Makefile uses
`sudo` for system Docker when `/var/run/docker.sock` is not writable by the
current user and `sudo` is available; `SUDO` can override this behavior.

```
Browser :5173 ──▶ web (node:24, Vite HMR) ──/api──▶ api (golang:1.27 + air) ──▶ db (postgres:18, mock schema)
                                                     :8080                         :55432
```

| Service | Image / source        | Notes                                                                 |
| ------- | --------------------- | --------------------------------------------------------------------- |
| `db`    | `postgres:18-alpine`  | Init scripts in `dev/db/initdb/`: schema, `mock.*` helpers, seed.     |
| `api`   | `dev/api.Dockerfile`  | Repo bind-mounted at `/src`; `air` (`dev/air.toml`) rebuilds on `.go` changes. |
| `web`   | `node:24-alpine`      | `web/` bind-mounted; `node_modules` in a named volume; `API_PROXY_TARGET=http://api:8080`. |

- File watching uses polling (air `poll`, Vite `VITE_USE_POLLING`) because
  bind mounts from a macOS host do not reliably deliver inotify events.
- Go module/build caches and `node_modules` live in named volumes, so
  restarts are fast and host artifacts never leak into the containers.
- The `db` healthcheck uses TCP so the API waits until init scripts
  (including seeding) have finished.
- `AUTH_HEADER` + `DEV_AUTH_IDENTITY` make Vite's proxy add the identity
  header, to exercise the "my usage" default (see
  [configuration.md](configuration.md#authentication-model)).
- The mock schema is the subset of Open WebUI tables the tracker reads; see
  [data-model.md](data-model.md#mock-database-development).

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
