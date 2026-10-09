# Open WebUI Cost Tracker

A small, read-only dashboard for **token usage and cost** across an
[Open WebUI](https://github.com/open-webui/open-webui) deployment. It queries
the Open WebUI **Postgres** database directly (source of truth) and renders
interactive charts.

- **Backend:** Go + [`pgx`](https://github.com/jackc/pgx), JSON API, all
  aggregation done in SQL.
- **Frontend:** Svelte 5 + Vite + [Apache ECharts](https://echarts.apache.org),
  built to static files and embedded into the Go binary.
- **Image:** multi-stage build, runtime on `distroless/static` (~20 MB).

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
model, user, chat or day. Provider-native aliases (`prompt_tokens` /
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
| `DATABASE_URL`         | —        | **Required.** Postgres DSN, e.g. `postgresql://user:pass@host/db`. |
| `LISTEN_ADDR`          | `:8080`  | HTTP bind address.                                                 |
| `AUTH_HEADER`          | —        | Header set by your auth proxy; empty disables the check.           |
| `AUTH_HEADER_REQUIRED` | `true`\* | Return `401` when the header is missing.                           |
| `DEFAULT_TIMEZONE`     | `UTC`    | Timezone for day/hour buckets (overridable per request).           |
| `MAX_SERIES`           | `8`      | Distinct time-series keys shown; the rest are folded into `other`. |
| `QUERY_TIMEOUT`        | `30s`    | Per-request query timeout.                                         |

\* defaults to `true` when `AUTH_HEADER` is set.

Authentication is delegated to an upstream auth proxy. The tracker simply
requires that the proxy-injected header (e.g. `X-Auth-Request-Email`) is
present, and logs the identity with each request. Put it behind your existing
SSO/auth proxy; do not expose it directly to the internet without one.

## API

| Endpoint              | Description                                                    |
| --------------------- | -------------------------------------------------------------- |
| `GET /api/health`     | Liveness + database ping.                                      |
| `GET /api/meta`       | Supported `groupBy` / `interval` values and defaults.          |
| `GET /api/summary`    | Totals for the range.                                          |
| `GET /api/usage`      | Breakdown rows + time series + totals.                         |
| `GET /api/models`     | Distinct model IDs in the range (for filters).                 |

`/api/usage` query parameters:

- `from`, `to` — unix seconds, `RFC3339`, or `YYYY-MM-DD` (date-only `to` is
  extended to end of day). Defaults to the last 30 days.
- `groupBy` — `model` (default), `user`, `chat`, `day`.
- `interval` — `day` (default) or `hour`. Auto-switches to `hour` for ranges
  ≤ 72h.
- `tz` — IANA timezone for buckets.
- `limit` — max distinct series (1–50).

Example:

```sh
curl -s 'http://localhost:8080/api/usage?from=2026-09-01&to=2026-09-30&groupBy=model' | jq
```

## Development

Requires Go 1.23+, Node 22+, and a reachable Postgres with the Open WebUI
schema.

```sh
# 1. Build the frontend once so the embed target exists
make web

# 2. Run the backend (frontend is served from the embedded build)
export DATABASE_URL='postgresql://openwebui:password@localhost:5432/openwebui'
go run .            # http://localhost:8080

# Frontend hot-reload against the running backend
cd web && npm run dev   # http://localhost:5173 (proxies /api -> :8080)
```

## Docker

```sh
cp .env.example .env   # set DATABASE_URL (and AUTH_HEADER)
docker compose up --build
```

Or build/run directly:

```sh
docker build -t owui-cost-tracker .
docker run --rm -p 8080:8080 \
  -e DATABASE_URL='postgresql://openwebui:password@host.docker.internal:5432/openwebui' \
  -e AUTH_HEADER=X-Auth-Request-Email \
  owui-cost-tracker
```

The image runs as a non-root user and contains only the static binary (with the
frontend embedded) plus CA certificates.
