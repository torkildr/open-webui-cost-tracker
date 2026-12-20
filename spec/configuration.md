# Configuration

Everything is configured through environment variables (`internal/config/config.go`).
The binary is otherwise stateless.

| Variable               | Default  | Description                                                                 |
| ---------------------- | -------- | --------------------------------------------------------------------------- |
| `DATABASE_URL`         | —        | Postgres DSN for the Open WebUI database. This or `DATABASE_HOST` is required. |
| `DATABASE_HOST`        | —        | Split connection variables, named as in Open WebUI; each overrides that part of `DATABASE_URL`. See [Database connection](#database-connection). |
| `DATABASE_PORT`        | `5432`   | 〃                                                                          |
| `DATABASE_USER`        | —        | 〃                                                                          |
| `DATABASE_PASSWORD`    | —        | 〃 (no URL-escaping needed)                                                 |
| `DATABASE_NAME`        | —        | 〃                                                                          |
| `DATABASE_SSLMODE`     | —        | `sslmode` (`disable`, `require`, `verify-full`, …). Tracker addition.       |
| `DATABASE_SCHEMA`      | —        | Schema holding Open WebUI's tables (sets `search_path`), as in Open WebUI.  |
| `DATABASE_TYPE`        | —        | Accepted for Open WebUI compatibility; must be `postgres`/`postgresql`.     |
| `LISTEN_ADDR`          | `:8080`  | HTTP bind address.                                                          |
| `BASE_PATH`            | *(empty)*| URL prefix to serve under, e.g. `/cost`. See below.                         |
| `AUTH_HEADER`          | *(empty)*| Header injected by the upstream auth proxy. Empty disables auth and scoping. |
| `AUTH_HEADER_REQUIRED` | `true`\* | Return `401` when the configured header is missing/empty.                   |
| `DEFAULT_TIMEZONE`     | `UTC`    | Fallback `tz` for day/hour buckets; validated with `time.LoadLocation`.     |
| `MAX_SERIES`           | `8`      | Distinct time-series keys kept; rest folded into `other`. Minimum 1.        |
| `QUERY_TIMEOUT`        | `30s`    | Per-request context deadline; bounds all DB work. Go duration syntax.       |

\* `AUTH_HEADER_REQUIRED` defaults to `true` only when `AUTH_HEADER` is set;
otherwise the check is skipped entirely.

Invalid values for `AUTH_HEADER_REQUIRED`, `MAX_SERIES`, `QUERY_TIMEOUT` fall
back to their defaults rather than failing startup. Missing or invalid database
settings and an invalid `BASE_PATH` are fatal.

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

## Database connection

Assembled in `internal/config/database.go`. The variable names are Open
WebUI's, so its configuration can be copied as-is.

- **`DATABASE_URL`** alone, e.g.

  ```
  postgresql://openwebui:secret@localhost:5432/openwebui
  postgresql://openwebui:secret@host.docker.internal:5432/openwebui   # container -> host
  postgresql://user:pass@db.internal:5432/openwebui?sslmode=require
  ```

  A libpq keyword/value DSN (`host=… dbname=…`) is also accepted, but only on
  its own.
- **Split variables** alone: `DATABASE_HOST` (required in this mode),
  `DATABASE_PORT` (default `5432`), `DATABASE_USER`, `DATABASE_PASSWORD`,
  `DATABASE_NAME`, optionally `DATABASE_SSLMODE`, `DATABASE_SCHEMA`.
- **Both**: `DATABASE_URL` is the base and every split variable that is set
  replaces that component, e.g. a URL without a password plus
  `DATABASE_PASSWORD` from a secret store. Open WebUI itself only uses the
  split variables when *all* of them are set (then replacing the URL), which
  this behavior includes.

Details:

- Values are URL-escaped when assembled, so passwords may contain `@ : / ? #`
  etc. (Open WebUI does not escape them.)
- `DATABASE_SCHEMA` is sent as the `search_path` runtime parameter, so the
  tracker's unqualified table names (`chat_message`, `"user"`) resolve in that
  schema. Without it, a non-`public` Open WebUI schema fails with
  "relation does not exist".
- `DATABASE_TYPE` other than `postgres`/`postgresql` (e.g. Open WebUI's
  `sqlite`) is rejected at startup, as is a non-Postgres URL scheme.
- pgx also honors the standard libpq variables (`PGHOST`, `PGSSLMODE`, …) as
  defaults for anything not set above.
- The assembled DSN contains the password; it is never logged, and config
  errors do not echo it.

## Database access is read-only

Every connection sets `default_transaction_read_only=on` as a startup
parameter (overriding the DSN and role defaults), so Postgres rejects any
write with SQLSTATE `25006`. That guards against tracker bugs, not against a
compromised process, which could `SET` it back. The privilege boundary is the
role: the tracker needs only `SELECT` on `chat_message`, `"user"` (user
labels), `model` (model labels and images), `"group"`, and `group_member`
(authorization). A dedicated role is
recommended:

```sql
CREATE ROLE cost_tracker LOGIN PASSWORD '...';
GRANT CONNECT ON DATABASE openwebui TO cost_tracker;
GRANT USAGE ON SCHEMA public TO cost_tracker;   -- or DATABASE_SCHEMA
GRANT SELECT ON TABLE chat_message, "user", model, "group", group_member TO cost_tracker;
```

Without `SELECT` on `model`, the model view fails with "permission denied";
without the group-table privileges, authenticated data requests fail during
scope resolution. Pointing the tracker at a read replica works too.

## Authentication model

Authentication is **delegated to an upstream auth proxy** (e.g. oauth2-proxy,
Authelia, Cloudflare Access, an ingress with SSO). The tracker does not
validate JWTs, sessions, or passwords. Authorization is per-user by default:
the identity scopes every data endpoint to the caller's own Open WebUI user,
except members of Open WebUI's `cost` group, who may view all users (D34).

Given `AUTH_HEADER=X-Auth-Request-Email`:

1. The proxy authenticates the user and adds the header to the upstream
   request. `GET /api/health` (probes) and the public integration assets
   the files directly under `{BASE_PATH}/owui/` (inert static JS; see
   [integration.md](integration.md) and [api.md](api.md#public-routes)) are
   exempt.
2. The tracker requires the header to be present (`401` otherwise, when
   `AUTH_HEADER_REQUIRED=true`).
3. The identity is included in the access log line for every request.
4. On the data endpoints (`summary`, `usage`, `chat-distribution`, `models`,
   `users`), the identity is mapped to an Open WebUI user (by id, else by
   email, case-insensitive). A member of any group named exactly `cost` may
   query all users or select one with the `user` parameter. Other callers are
   restricted to their own messages, regardless of the `user` parameter (which
   may only repeat their id; otherwise `403`). Group membership is checked
   directly in `group_member`; membership in a child group is not inherited.
5. `GET /api/me` reports the identity, the mapped user, and the resulting
   scope (`"self"` for ordinary authenticated users, `"all"` for `cost` group
   members and callers without an identity), so clients know whether the server
   enforces the restriction. The dashboard hides the user filter when scoped.

What this means:

- The tracker **trusts the network path**. It must not be exposed directly to
  the internet or to clients that can spoof the header; bind it to an internal
  interface or put it strictly behind the proxy.
- If `AUTH_HEADER` is empty, all endpoints are open and unscoped. That is only
  appropriate on an isolated network. (The same holds when the header is
  configured but absent and `AUTH_HEADER_REQUIRED=false`.)
- An identity that maps to no Open WebUI user is rejected on the data
  endpoints with `403` — it never falls back to all users, which would leak
  everyone's usage to a typo or a removed account. Configure the proxy to send
  an id or an email that exists in the `"user"` table; a bare username does not
  map.
- The `user` view and `/api/users` only show the caller themselves while
  self-scoped; `cost` group members can see all users and use the user filter.

Unmapped identities are still rejected on data endpoints even if the request
claims a group: access is derived from the mapped Open WebUI user and database
membership, never from a client-supplied role or group header.

Common header names: `X-Forwarded-User`, `X-Forwarded-Email`,
`X-Auth-Request-Email`. The value must be the Open WebUI user id or the user's
email (case-insensitive).

In the dev stack, `DEV_AUTH_IDENTITY` (with `AUTH_HEADER`) makes Vite's
`/api` proxy add the header, standing in for the auth proxy. Use one of the
mock users' ids or emails (e.g. `user2@example.test`), or the data endpoints
will answer `403`. It exists only in `web/vite.config.ts`; the server has no
equivalent.

## Deployment notes

- `docker-compose.yaml` passes `DATABASE_URL` and the split `DATABASE_*`
  variables from the environment/`.env` and publishes `${PORT:-8080}`.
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
