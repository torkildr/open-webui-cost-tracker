# Open WebUI Cost Tracker

A small, read-only dashboard for **token usage and cost** across an
[Open WebUI](https://github.com/open-webui/open-webui) deployment. It queries
the Open WebUI **Postgres** database directly (source of truth) and renders
interactive charts.

- **Backend:** Go + [`pgx`](https://github.com/jackc/pgx), JSON API, all
  aggregation done in SQL.
- **Frontend:** Svelte 5 + Vite + Tailwind v4 +
  [Apache ECharts](https://echarts.apache.org), styled after Open WebUI's admin
  Analytics page (and following its light/dark theme), built to static files
  and embedded into the Go binary.
- **Image:** multi-stage build, runtime on `distroless/static` (~15 MB). Builds
  natively for any target platform, e.g. `--platform linux/amd64` on arm64.

> **Design docs:** see [`spec/`](spec/README.md) for architecture, the data
> model, the API contract, configuration, and the decision log. Keep them in
> sync with the code (see [`AGENTS.md`](AGENTS.md)).

## How it works

Open WebUI stores every chat message in the `chat_message` table. Assistant
messages carry a `usage` JSON document. Open WebUI's `normalize_usage()`
(`backend/open_webui/utils/response.py`) guarantees the canonical keys:

```json
{
  "input_tokens": 13566,
  "output_tokens": 1404,
  "total_tokens": 14970,
  "cost": 0.041172,
  "is_byok": false,
  "cost_details": { "upstream_inference_cost": 0.026252 }
}
```

`cost` is in **USD**. The tracker sums `cost` and the token counts, grouped by
model, user or day, and shows how cost is distributed across chats
(without listing individual chats). Provider-native aliases (`prompt_tokens` /
`completion_tokens`) are used as a fallback.

The relevant schema (see `models/chat_messages.py` in the Open WebUI source):

| column       | notes                                   |
| ------------ | --------------------------------------- |
| `id`         | `{chat_id}-{message_id}`                |
| `chat_id`    | FK to `chat.id`                         |
| `user_id`    | Open WebUI user id                      |
| `role`       | filter to `assistant`                   |
| `model_id`   | model that served the response          |
| `usage`      | JSON: tokens, cost, details             |
| `created_at` | epoch seconds (indexed)                 |
| `updated_at` | epoch seconds                           |

## Configuration

All configuration is via environment variables:

| Variable               | Default  | Description                                                        |
| ---------------------- | -------- | ------------------------------------------------------------------ |
| `DATABASE_URL`         | —        | Postgres DSN, e.g. `postgresql://user:pass@host/db`.               |
| `DATABASE_HOST`, `_PORT`, `_USER`, `_PASSWORD`, `_NAME` | — | Split alternative, named as in Open WebUI; override parts of `DATABASE_URL`. One of the two is required. |
| `DATABASE_SSLMODE`, `DATABASE_SCHEMA` | — | `sslmode`; schema of Open WebUI's tables (`search_path`). |
| `LISTEN_ADDR`          | `:8080`  | HTTP bind address.                                                 |
| `BASE_PATH`            | —        | URL prefix to serve under, e.g. `/cost` (proxy keeps the prefix).  |
| `AUTH_HEADER`          | —        | Header set by your auth proxy; empty disables auth and scoping.    |
| `AUTH_HEADER_REQUIRED` | `true`\* | Return `401` when the header is missing.                           |
| `DEFAULT_TIMEZONE`     | `UTC`    | Timezone for day/hour buckets (overridable per request).           |
| `MAX_SERIES`           | `8`      | Distinct time-series keys shown; the rest are folded into `other`. |
| `QUERY_TIMEOUT`        | `30s`    | Per-request query timeout.                                         |

\* defaults to `true` when `AUTH_HEADER` is set.

Authentication is delegated to an upstream auth proxy. The tracker requires
that the proxy-injected header (e.g. `X-Auth-Request-Email`) is present, logs
the identity with each request, and **scopes all usage data to the Open WebUI
user the identity maps to** (by user id or email). Other users' data is never
returned to a scoped caller; an identity that maps to no user gets `403`. Put
it behind your existing SSO/auth proxy; do not expose it directly to the
internet without one.

## API

| Endpoint              | Description                                                    |
| --------------------- | -------------------------------------------------------------- |
| `GET /api/health`     | Liveness + database ping.                                      |
| `GET /api/meta`       | Supported `groupBy` / `interval` values and defaults.          |
| `GET /api/summary`    | Totals for the range.                                          |
| `GET /api/usage`      | Breakdown rows + time series + totals.                         |
| `GET /api/models`     | Distinct model IDs in the range (for filters).                 |
| `GET /api/model-image?id=` | Model profile image from Open WebUI's `model` table (raster `data:` URLs only). |
| `GET /api/chat-distribution` | Histogram + stats of cost/tokens per chat (no chat ids). |

`/api/usage` query parameters:

- `from`, `to` — unix seconds, `RFC3339`, or `YYYY-MM-DD` (date-only `to` is
  extended to end of day). Defaults to the last 30 days.
- `groupBy` — `model` (default), `user`, `day`.
- `interval` — `day` (default) or `hour`. Auto-switches to `hour` for ranges
  ≤ 72h.
- `tz` — IANA timezone for buckets.
- `limit` — max distinct series (1–50).

The dashboard itself uses paths per view (`/models`, `/users`, `/days`,
`/chats`) with the range and sort in the query string, e.g.
`/users?from=now-7d&to=now&sort=requests&dir=desc`, so views can be bookmarked and
survive reload.

Example:

```sh
curl -s 'http://localhost:8080/api/usage?from=2026-09-01&to=2026-09-30&groupBy=model' | jq
```

## Linking from Open WebUI

Open WebUI loads `/static/loader.js` on every page and ships it empty as a
customization hook. Point that path at the tracker
(`GET {BASE_PATH}/owui/link.js`) in your reverse proxy and a **"Cost"** entry
appears in Open WebUI's sidebar, built to match "New Chat" / "Search". The
script is a normal static asset; see [`spec/integration.md`](spec/integration.md)
for how it works and a Caddy example.

| Endpoint          | Description                                                          |
| ----------------- | ------------------------------------------------------------------- |
| `GET /owui/link.js` | Sidebar-injection script for Open WebUI (served as `/static/loader.js`). |

## Development

Everything runs in containers; only Docker or Podman (with compose) is needed.
When using system Docker and the current user cannot write to
`/var/run/docker.sock`, Make uses `sudo` if available. Override with `SUDO=` to
disable that, or `SUDO=sudo` to force it (for a custom Docker socket, for
example).
The dev stack is a mock Open WebUI Postgres seeded with ~90 days of pretend
usage, the Go API with live reload ([air](https://github.com/air-verse/air)),
and the Vite dev server with HMR.

```sh
make dev     # foreground; or `make up` / `make down`
```

| URL                      | What                                       |
| ------------------------ | ------------------------------------------ |
| http://localhost:5173    | Dashboard (Vite, proxies `/api` to the API) |
| http://localhost:8080    | API (rebuilt on `.go` changes)             |
| `localhost:55432`        | Mock DB, `openwebui` / `password`          |

Ports are overridable with `WEB_PORT`, `API_PORT`, `DB_PORT`.
`BASE_PATH=/cost make dev` serves everything under `/cost/`, as in production. Seeding on first
start is controlled by `MOCK_SEED` (`0` to start empty), `MOCK_SEED_DAYS`,
`MOCK_SEED_USERS`, `MOCK_SEED_PER_DAY`.
`AUTH_HEADER=X-Forwarded-Email DEV_AUTH_IDENTITY=user2@example.test make dev`
makes Vite send that header like an auth proxy would; the identity must be a
mock user's id or email (e.g. `user2@example.test`), since the server scopes
all data to that user. Dev databases created before the
`model` table was mocked need `make reseed` for model names and images.

### Mock data

The mock schema (`dev/db/initdb/`) mirrors the subset of Open WebUI tables the
tracker reads. Helpers in the `mock` schema insert pretend data:

```sh
make seed DAYS=30 PER_DAY=200   # append generated history
make reseed                     # reapply mock helpers, empty, then seed
make mock-sql                   # reapply dev/db/initdb/01-02 (new tables, edited helpers)
make reset                      # empty all tables
make nuke                       # drop volumes; DB re-inits on next start
make psql
```

```sql
-- One message: model, user, input, output, cost (NULL = provider sent no cost)
SELECT mock.add_message('gpt-4o', 'u-01', 1200, 300, 0.0123);
SELECT mock.add_message('llama3.1:8b', p_at => now() - interval '2 days');
-- Exact usage payload, e.g. provider aliases or malformed values
SELECT mock.add_message('gpt-4o', p_usage => '{"prompt_tokens": 10, "cost": "oops"}');
```

`mock.seed()` is deterministic and deliberately includes edge cases: Ollama-style
rows without cost, alias-only usage, string-typed cost, `NULL` model, and
user-role messages without usage.

### Checks

```sh
make check   # go vet + svelte-check
make test    # Go unit + SQL tests (against the mock Postgres) + Vitest
make image   # production image (runs checks, Go unit tests and Vitest)
make release # local GHCR-style tags derived from the Git remote; does not push
make upgrade # bump Go modules and npm packages to latest (majors too); review the diff
```

## Docker

```sh
cp .env.example .env   # set DATABASE_URL or DATABASE_* (and AUTH_HEADER)
docker compose up --build   # against a real Open WebUI database
```

Pushes to `main` publish a multi-arch (`amd64`/`arm64`) image to
`ghcr.io/<owner>/<repo>` via GitHub Actions.
`make release` builds the current checkout locally and tags it as
`ghcr.io/<owner>/<repo>:latest` and `:sha-<short>` using the `origin` remote;
it does not push. Set `REMOTE=` to use a different Git remote, or override
`GHCR_REPO`/`RELEASE_IMAGE` as needed.

Or build/run directly:

```sh
docker build -t owui-cost-tracker .
docker run --rm -p 8080:8080 \
  -e DATABASE_URL='postgresql://openwebui:password@host.docker.internal:5432/openwebui' \
  -e AUTH_HEADER=X-Auth-Request-Email \
  owui-cost-tracker
```

The image runs as a non-root user and contains only the static binary (with the
frontend embedded) plus CA certificates. It has a `HEALTHCHECK`
(`/tracker healthcheck`, probing `/api/health` including the database), so
`docker ps` shows `healthy`/`unhealthy`.
