# HTTP API

Base path: `{BASE_PATH}/api` (`/api` by default; see
[configuration.md](configuration.md#base_path)). Paths below omit the
prefix. All responses are `application/json; charset=utf-8`. All endpoints
are `GET` and read-only. Unknown `GET /api/*` paths return
`404 {"error":"not found"}`.

## Common query parameters

| Parameter | Type   | Default        | Notes                                                                 |
| --------- | ------ | -------------- | --------------------------------------------------------------------- |
| `from`    | time   | `now - 30d`    | Inclusive lower bound.                                                |
| `to`      | time   | `now`          | Inclusive upper bound.                                                |
| `tz`      | string | `DEFAULT_TIMEZONE` | IANA zone used for day/hour buckets (validated with `time.LoadLocation`). |
| `user`    | string | *(all)*        | Open WebUI user id. Restricts `summary`, `usage`, `chat-distribution`, `models` and `users` to that user's messages and is echoed as `range.user`. Unknown ids yield empty results. An authenticated caller who is not in the `cost` group is restricted to themselves; any other `user` (including `all`) is a `403`. Members of `cost` may use any user id or omit the parameter for all users. |

Time values accept:

- Unix seconds, e.g. `1759449600`
- RFC 3339, e.g. `2026-10-01T00:00:00Z`
- Plain date, e.g. `2026-10-01` (date-only `to` is extended to `23:59:59`)

`to` must not be before `from`.

## `GET /api/health`

Liveness plus a database ping, bounded to 2 s so probes get a prompt answer.
**Exempt from the `AUTH_HEADER` check**, so container, proxy, and orchestrator
probes work without an identity; it reveals nothing beyond up/down.

- `200 {"status":"ok"}`
- `503 {"error":"database unavailable"}` (also when the ping exceeds 2 s)

## `GET /api/meta`

Static capability discovery for clients.

```json
{
  "default_timezone": "UTC",
  "max_series": 8,
  "group_by": ["model", "user", "day"],
  "chat_metrics": ["cost", "tokens"],
  "intervals": ["day", "hour"]
}
```

## `GET /api/model-image?id=`

A model's profile image, decoded from `meta.profile_image_url` in Open
WebUI's `model` table. Served only for base64 `data:` URLs whose bytes are
PNG, JPEG, WebP or GIF (`Content-Type` is sniffed, not taken from the URL),
up to 2 MiB.

- `200` with the image, `ETag`, `Cache-Control: private, max-age=300`,
  `X-Content-Type-Options: nosniff` and `Content-Security-Policy:
  default-src 'none'`; `304` on a matching `If-None-Match`.
- `404 {"error":"no image"}` for unknown/deleted models, no image, remote
  URLs, paths, SVG or invalid data.
- `400` without `id`.

## `GET /api/models`

Distinct `model_id`s present in the range, for filter menus. Accepts the common
range parameters (timezone is validated but not otherwise used), including the
`user` scope: self-scoped callers see only their own models; `cost` group
members see models for the selected user or all users.

```json
{ "models": ["gpt-4o", "claude-sonnet-4", "llama3.1:8b"] }
```

## `GET /api/users`

Users with usage in the range, for the user filter, ordered by label. Labels
follow the `user` grouping (`name` → `email` → id). Messages without a
`user_id` are not listed. Self-scoped callers see only themselves (when they
have usage in the range); `cost` group members see users in the selected scope.

```json
{ "users": [{ "id": "6f1c…", "label": "Alice" }, { "id": "a83e…", "label": "bob@example.com" }] }
```

## `GET /api/me`

The caller's identity (the `AUTH_HEADER` value) and the Open WebUI user it
maps to: matched against `"user".id`, else `"user".email`
(case-insensitive). `scope` says whether the data endpoints restrict the
caller to that user. A mapped user directly belonging to a group named exactly
`cost` gets `scope: "all"`.

```json
{ "identity": "alice@example.com", "user": { "id": "6f1c…", "label": "Alice" }, "scope": "self" }
```

`identity` is `null` without `AUTH_HEADER` (or when the header is absent and
not required); `user` is `null` when nothing matches. `scope` is `"self"` for
an ordinary authenticated user, `"all"` for a `cost` group member or without
an identity. Note that `"self"` with a `null` `user` means the identity maps
to no Open WebUI user: the data endpoints will answer `403` until the proxy
sends an identity that maps (an id or an email).

## `GET /api/summary`

Range totals only.

```json
{
  "range": {
    "from": "2026-09-09T00:00:00Z",
    "to": "2026-10-09T12:34:56Z",
    "from_unix": 1757376000,
    "to_unix": 1759997696,
    "timezone": "UTC"
  },
  "totals": {
    "cost": 12.3456,
    "input_tokens": 1234567,
    "output_tokens": 234567,
    "total_tokens": 1469134,
    "requests": 890,
    "users": 42,
    "chats": 300,
    "uncosted_requests": 12
  }
}
```

## `GET /api/usage`

The main endpoint: breakdown rows, range totals, and a time series in one
payload.

| Extra parameter | Type   | Default   | Notes                                                                  |
| --------------- | ------ | --------- | ---------------------------------------------------------------------- |
| `groupBy`       | enum   | `model`   | One of `model`, `user`, `day`. Invalid values (including the removed `chat`) fall back to `model`. |
| `interval`      | enum   | auto      | `day` or `hour`. Invalid values return `400`. Auto = `hour` when the range is ≤ 72h, otherwise `day`. |
| `limit`         | int    | `MAX_SERIES` | 1–50. Caps distinct time-series keys; the rest are folded into `other`. Invalid values are ignored. |

### Response

```json
{
  "range": {
    "from": "2026-09-09T00:00:00Z",
    "to": "2026-10-09T12:34:56Z",
    "from_unix": 1757376000,
    "to_unix": 1759997696,
    "timezone": "UTC",
    "interval": "day",
    "groupBy": "model"
  },
  "totals": { "...": "same shape as /api/summary totals" },
  "rows": [
    {
      "key": "gpt-4o",
      "label": "gpt-4o",
      "cost": 9.87,
      "input_tokens": 900000,
      "output_tokens": 120000,
      "total_tokens": 1020000,
      "requests": 500,
      "users": 20,
      "chats": 180
    }
  ],
  "timeseries": [
    {
      "time": "2026-09-09",
      "key": "gpt-4o",
      "cost": 0.42,
      "input_tokens": 40000,
      "output_tokens": 5000,
      "total_tokens": 45000,
      "requests": 31
    }
  ],
  "series_keys": ["gpt-4o", "claude-sonnet-4", "other"]
}
```

Semantics:

- `rows` is sorted by `cost` descending, then `key` ascending.
- `timeseries[].time` is `YYYY-MM-DD` for `interval=day`, or
  `YYYY-MM-DDTHH:00` for `interval=hour`.
- `series_keys` is the ordered legend; it always matches the distinct `key`s in
  `timeseries` (including `other` when folding occurred).
- `totals.uncosted_requests` counts requests whose `usage.cost` is missing or
  not a number (they contribute `0` to `cost`).
- `totals` counts distinct `users`/`chats` across the whole range; `rows[].users`
  and `rows[].chats` are distinct counts *within* each group.

## `GET /api/chat-distribution`

How usage is spread across chats, without identifying any chat. Chat ids are
aggregated away in SQL and never returned (see
[decisions.md](decisions.md#d18-chats-are-only-reported-as-a-distribution)).

| Extra parameter | Type | Default | Notes                                           |
| --------------- | ---- | ------- | ----------------------------------------------- |
| `metric`        | enum | `cost`  | `cost` or `tokens`. Invalid values return `400`. |

```json
{
  "range": { "...": "as /api/summary", "metric": "cost" },
  "totals": { "...": "same shape as /api/summary totals" },
  "stats": {
    "count": 1164,
    "mean": 0.0469,
    "median": 0.0202,
    "p90": 0.115,
    "p99": 0.381,
    "max": 0.912,
    "top_1pct_share": 0.11,
    "top_10pct_share": 0.47
  },
  "buckets": [
    { "min": 0, "max": 0, "chats": 68, "requests": 116, "cost": 0,
      "input_tokens": 0, "output_tokens": 0, "total_tokens": 0 },
    { "min": 0.02, "max": 0.05, "chats": 225, "requests": 464, "cost": 7.26,
      "input_tokens": 2481330, "output_tokens": 281904, "total_tokens": 2763234 },
    { "min": 1000, "max": null, "...": "..." }
  ]
}
```

Semantics:

- A chat's value is the sum of its qualifying assistant messages **within the
  range**; chats spanning the boundary count partially.
- `stats` are over that per-chat value in `metric` units (USD or tokens).
  `top_Npct_share` is the share of the metric total held by the top N% of
  chats (rounded up to at least one chat).
- `buckets` hold chats with `min <= value < max`, on a 1-2-5 log scale
  (`cost`: $0.0001 … $1000; `tokens`: 10 … 10M). `max: null` is the open-ended
  last bucket; `min == max == 0` holds chats with no cost/tokens and comes
  first when present. A bucket with `min: 0, max: <first edge>` holds values
  below the first edge.
- Every bucket carries both cost and token sums regardless of `metric`.
- Interior empty buckets are included (so histograms have no gaps); leading
  and trailing empty ones are not.

### Time-series folding

`limitSeries` in `internal/api/handlers.go`:

1. Sum cost per key.
2. Keep the top `limit` keys by cost (ties broken by key ascending).
3. Merge all remaining points into a single key named `other`, summing cost,
   tokens, and requests per time bucket.
4. Sort points by `(time, key)`.

`other` appears in `series_keys` only when folding actually happened.

## Errors

Error bodies are always `{"error": "<message>"}`.

| Status | Cause                                                        |
| ------ | ------------------------------------------------------------ |
| `400`  | Unparseable time, `to < from`, invalid `tz`, invalid `interval`. |
| `401`  | Auth header configured and required but missing. Exempt: `/api/health` and the files directly under `{BASE_PATH}/owui/` (see [configuration.md](configuration.md)). |
| `403`  | The identity maps to no Open WebUI user, or a `user` parameter other than the caller's own while self-scoped. |
| `500`  | Database error, or query cancelled by `QUERY_TIMEOUT`.       |
| `503`  | `/api/health` when the database ping fails.                  |

## Static frontend

Anything under the base path but not under `api/` is served from the embedded
SPA:

- Existing files are served as-is; `assets/*` (content-hashed by Vite) get
  `Cache-Control: public, max-age=31536000, immutable`.
- Text assets containing the `__BASE_PATH__` token (e.g. the Open WebUI sidebar
  script at `owui/link.js`) are rendered once at startup with the token replaced
  by `BASE_PATH/`. Rendering is generic (`internal/api/assets.go`); adding such
  an asset is just adding a file under `web/public/`.
- Rendered assets and `index.html` are held in memory and served with
  `Cache-Control: no-cache` and a content-hash `ETag` (`304` on
  `If-None-Match`).
- Extensionless paths that are not files (including directories) return
  `index.html` with `<base href="{BASE_PATH}/">` injected, so refreshes on any
  route work. The SPA routes on these paths client-side (`models`, `users`,
  `days`, `chats`; see [frontend.md](frontend.md#routing)). Missing paths with
  an extension (`assets/old.js`, `favicon.png`) return `404`.
- If the binary was built without a frontend, these paths return `404`.
- Every response carries `X-Content-Type-Options: nosniff` and
  `Content-Security-Policy: frame-ancestors 'self'` (framing only by the same
  origin, which the inline view in Open WebUI is).

### Public routes

Auth is decided by route, not by path prefix: a public mux holds exactly
`GET /api/health` and `GET /owui/{name}`, and hands everything else to the
authenticated mux. `owui/{name}` is one path segment, looked up in a table of
the files directly under `web/public/owui/` built at startup; anything else is
`404`, with no `index.html` fallback. So without the auth header only those
files are reachable. See [integration.md](integration.md).

The dashboard sends `tz` set to the browser's timezone.
