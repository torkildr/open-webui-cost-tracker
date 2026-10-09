# Configuration

Everything is configured through environment variables (`internal/config/config.go`).
The binary is otherwise stateless.

| Variable               | Default  | Description                                                                 |
| ---------------------- | -------- | --------------------------------------------------------------------------- |
| `DATABASE_URL`         | —        | **Required.** Postgres DSN for the Open WebUI database.                     |
| `LISTEN_ADDR`          | `:8080`  | HTTP bind address.                                                          |
| `BASE_PATH`            | *(empty)*| URL prefix to serve under, e.g. `/cost`. See below.                         |
| `AUTH_HEADER`          | *(empty)*| Header injected by the upstream auth proxy. Empty disables the check.       |
| `AUTH_HEADER_REQUIRED` | `true`\* | Return `401` when the configured header is missing/empty.                   |
| `DEFAULT_TIMEZONE`     | `UTC`    | Fallback `tz` for day/hour buckets; validated with `time.LoadLocation`.     |
| `MAX_SERIES`           | `8`      | Distinct time-series keys kept; rest folded into `other`. Minimum 1.        |
| `QUERY_TIMEOUT`        | `30s`    | Per-request context deadline; bounds all DB work. Go duration syntax.       |

\* `AUTH_HEADER_REQUIRED` defaults to `true` only when `AUTH_HEADER` is set;
otherwise the check is skipped entirely.

Invalid values for `AUTH_HEADER_REQUIRED`, `MAX_SERIES`, `QUERY_TIMEOUT` fall
back to their defaults rather than failing startup. A missing `DATABASE_URL` or an
invalid `BASE_PATH` is fatal.

## `BASE_PATH`

Mounts the whole service (API and UI) under a URL prefix, so a reverse proxy
can expose it next to Open WebUI, e.g. `https://chat.example.com/cost/`.

- Normalized: leading slash added, trailing slashes removed (`cost/` →
  `/cost`). Empty or `/` means the root.
- Segments may contain only `A-Z a-z 0-9 . _ ~ -`; `.`/`..` and empty segments
  are rejected. The value is embedded in HTML, so this is enforced at startup.
- With `BASE_PATH=/cost`: `/cost` redirects (301) to `/cost/`, the UI is at
  `/cost/`, the API at `/cost/api/*`, and anything outside the prefix is
  `404`. The proxy must forward the prefix unchanged (do not strip it).
- Runtime only: the same image works under any prefix (see
  [frontend.md](frontend.md#build-base-path--dev-server)).
- Serving from Open WebUI's origin also shares its `localStorage.theme`, so the
  dashboard follows the user's Open WebUI theme.

Example (nginx, Open WebUI at `/`):

```nginx
location /cost/ {
    proxy_pass http://cost-tracker:8080;   # no URI part: prefix is kept
    proxy_set_header X-Auth-Request-Email $upstream_http_x_auth_request_email;
}
```

## `DATABASE_URL`

This is the same variable Open WebUI uses; you can copy its value. Examples:

```
postgresql://openwebui:secret@localhost:5432/openwebui
postgresql://openwebui:secret@host.docker.internal:5432/openwebui   # container -> host
postgresql://user:pass@db.internal:5432/openwebui?sslmode=require
```

The tracker needs only `SELECT` on `chat_message` (and `user`, only when
`groupBy=user`, for display names). A dedicated read-only role is recommended:

```sql
CREATE ROLE cost_tracker LOGIN PASSWORD '...';
GRANT CONNECT ON DATABASE openwebui TO cost_tracker;
GRANT USAGE ON SCHEMA public TO cost_tracker;
GRANT SELECT ON TABLE chat_message TO cost_tracker;
GRANT SELECT ON TABLE "user" TO cost_tracker;   -- for groupBy=user labels
```

## Authentication model

Authentication is **delegated to an upstream auth proxy** (e.g. oauth2-proxy,
Authelia, Cloudflare Access, an ingress with SSO). The tracker does not
validate JWTs, sessions, or passwords.

Given `AUTH_HEADER=X-Auth-Request-Email`:

1. The proxy authenticates the user and adds the header to the upstream
   request. `GET /api/health` is exempt so probes need no identity.
2. The tracker requires the header to be present (`401` otherwise, when
   `AUTH_HEADER_REQUIRED=true`).
3. The identity is included in the access log line for every request.

What this means:

- The tracker **trusts the network path**. It must not be exposed directly to
  the internet or to clients that can spoof the header; bind it to an internal
  interface or put it strictly behind the proxy.
- If `AUTH_HEADER` is empty, all endpoints are open. That is only appropriate
  on an isolated network.
- There is no authorization/role model: any authenticated user can see all
  usage data.

Common header names: `X-Forwarded-User`, `X-Forwarded-Email`,
`X-Auth-Request-Email`.

## Deployment notes

- `docker-compose.yaml` reads `DATABASE_URL` from the environment/`.env` and
  publishes `${PORT:-8080}`.
- `AUTH_HEADER_REQUIRED=true` is the compose default.
- Health: the image has a `HEALTHCHECK` running `/tracker healthcheck`, which
  requests its own `GET {BASE_PATH}/api/health` (derived from `LISTEN_ADDR`
  and `BASE_PATH`; wildcard hosts are probed on loopback) and exits `0`/`1`.
  `docker-compose.yaml` repeats it, because Podman's default OCI image format
  drops `HEALTHCHECK` (`make image` builds with `--format docker`). The check
  includes the database, so the container reports `unhealthy` while the
  database is unreachable; for Kubernetes, use an `httpGet` readiness probe on
  the same path rather than a liveness probe, to avoid restart loops during
  database outages.
- The service performs no writes, so it is safe to point at a replica if one
  exists.
