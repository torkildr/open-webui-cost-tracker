# Decision Log

Architecture decisions for the Open WebUI Cost Tracker. Each entry records the
context, the decision, why it was made, and the consequences. Keep this file in
sync with reality: when a decision changes, edit the entry (or add a new one
that supersedes it) rather than silently diverging.

---

## D1. Open WebUI Postgres is the source of truth

**Context.** Usage data could be collected by instrumenting Open WebUI (plugin,
proxy, log scraping) or by reading its database.

**Decision.** Read the Open WebUI Postgres database directly. The tracker owns
no database of its own and adds no tables.

**Rationale.** Open WebUI already persists the usage payload for every
assistant message. Reading it is zero-touch (no changes to the Open WebUI
deployment), transactional with chat state, and survives tracker restarts.
Instrumentation would duplicate data and add a failure point.

**Consequences.**

- Postgres only; SQLite-backed Open WebUI instances are unsupported
  (`json_typeof`, `AT TIME ZONE`, `"user"` quoting are Postgres-flavored).
- Schema coupling to Open WebUI; a breaking upstream migration can break the
  tracker. This is mitigated by documenting the exact contract in
  [data-model.md](data-model.md) and keeping queries defensive
  (`COALESCE`, alias fallbacks).
- The tracker should use a read-only DB role.

---

## D2. Cost is read from `usage.cost`, not computed

**Context.** Open WebUI itself does not compute cost in this version and the
`model` table has no pricing fields. A cost tracker must therefore get cost
from somewhere: a bundled price catalog, a tracker-managed pricing table, or
the `usage` payload itself.

**Decision.** Use `usage.cost` (USD) as recorded by the provider/proxy that
served the request (e.g. LiteLLM or an OpenAI-compatible gateway). Do not ship
a price catalog and do not maintain a `model_pricing` table in the MVP.

**Rationale.** The deployment in question already receives cost in the usage
payload, including `cost_details` and `is_byok`. That value reflects the actual
provider and contract (including discounts and BYOK), which a static catalog
would approximate poorly and require ongoing maintenance to keep current.

**Consequences.**

- Messages without `cost` contribute `0` to cost; tokens are still counted.
  Cost totals are therefore a lower bound when providers omit cost.
- No per-model price editing UI. If a future deployment lacks cost in `usage`,
  a pricing catalog would be an additive feature (see open questions).
- Cost is assumed to be USD; there is no currency handling or conversion.

---

## D3. Read-only service

**Context.** The tracker could store materialized aggregates, pricing, alerts,
or users.

**Decision.** The service issues only `SELECT` queries. It never migrates,
writes, caches, or schedules.

**Rationale.** Simplest possible operational model: no migrations to run, no
state to back up, no consistency issues with Open WebUI, and a small attack
surface. Existing Open WebUI indexes make on-demand aggregation fast enough.

**Consequences.**

- Every request re-queries Postgres. Dashboard load is bounded by query time
  and `QUERY_TIMEOUT`, not by cache invalidation.
- If usage grows such that repeated aggregation becomes expensive, a
  materialized view or read-through cache would be a new, explicit decision.
- There is no audit log or user data retention concern beyond HTTP access logs.

---

## D4. Go + pgx + `net/http`

**Context.** Backend could be Python (FastAPI, like Open WebUI), Node, or Go.

**Decision.** Go 1.23 with `github.com/jackc/pgx/v5` and the standard library
router (`http.ServeMux` with method patterns). No web framework.

**Rationale.** A single static, small binary with fast startup and low memory;
`pgx` is the highest-quality Postgres driver in Go and supports the
`json_typeof`-based queries well; Go 1.22+ `ServeMux` handles the handful of
routes without a dependency. Minimal dependencies keep the image and supply
chain small.

**Consequences.**

- Handlers and middleware are hand-written (logging, recovery, timeout,
  header auth) — about 200 lines total.
- Go 1.26+ required (language version in `go.mod`, see D14 and D15); the
  build toolchain is newer, see D13.
- JSON encoding uses `encoding/json` with struct tags; response shapes are
  duplicated between Go structs and TypeScript types. Keep them in sync when
  the API changes (see [api.md](api.md)).

---

## D5. SQL aggregation, Go only folds top-N series

**Context.** Aggregation could be done by streaming rows into Go, or in SQL.

**Decision.** All filtering, grouping, and summing happens in Postgres. Go
only applies the presentation-oriented top-N time-series folding.

**Rationale.** The `chat_message` table can be large. Summing in the database
transfers only aggregates and can use the existing indexes; row counts returned
to Go are small. The top-N fold depends on the full set of series and is cheap
once the per-bucket results are small.

**Consequences.**

- Query performance depends on Open WebUI's indexes. The shared CTE filters on
  `role`, `usage IS NOT NULL`, and `created_at`, and groups on
  `model_id`/`user_id`, which the existing indexes cover.
- Time-series cardinality sent over the wire is not capped (only the *displayed*
  series are folded). A chatty model/user set could still return many buckets;
  `MAX_SERIES` limits the UI, not the query. See open questions.
- SQL dialects are Postgres-specific by design (see D1).

---

## D6. Svelte + ECharts embedded in the binary, distroless runtime

**Context.** Frontend could be served separately (Nginx/CDN) or embedded.
Chart libraries ranged from uPlot (tiny, more hand-rolling) to ECharts (rich
interactions).

**Decision.** Svelte 5 + Vite + `echarts/core` (tree-shaken module imports),
built to static assets and embedded with `//go:embed`. Runtime image is
`distroless/static-debian12:nonroot` (now `debian13`, see D15).

**Rationale.** One deployable artifact, no CORS or static-hosting story, and a
very small image. ECharts gives zoom, tooltips, stacked areas, legends, and
responsiveness out of the box, which would need substantial custom code with
uPlot. Svelte compiles away, yielding a small runtime with no virtual DOM.

**Consequences.**

- The frontend must be built before `go build`. A `web/dist/.gitkeep`
  placeholder keeps Go builds working pre-frontend-build; Vite removes it.
- The chart bundle is ~624 KB raw / ~212 KB gzipped (ECharts 6, see D14); acceptable for an internal
  tool, but code-splitting or uPlot would be the lever if latency matters.
- The runtime image contains only the binary (which embeds the UI), CA
  certificates, and the embedded tzdata; no shell. `time/tzdata` is imported so
  timezone validation works without OS files.

---

## D7. `chat_message` instead of the legacy `chat` JSON blob

**Context.** Historically Open WebUI stored chat history, including usage, as
JSON inside `chat.chat`. Recent versions introduced the normalized
`chat_message` table and backfill it from the blob.

**Decision.** Query only `chat_message`.

**Rationale.** It is the maintained, indexed representation in the targeted
Open WebUI version. `model_id`, `user_id`, `role`, and `created_at` are actual
columns with indexes, which makes SQL aggregation clean and fast. The
migration backfills legacy chats, so old data is present.

**Consequences.**

- Open WebUI instances older than the `chat_message` migration
  (`8452d01d26d7`) are unsupported until upgraded.
- Chats created or edited before the migration are covered only to the extent
  the migration copied them; messages added directly to the blob without
  upserting `chat_message` would be invisible. In the targeted version the
  application always writes `chat_message`.

---

## D8. Auth delegated to an upstream proxy via a configurable header

**Context.** Auth options included verifying Open WebUI JWTs with
`WEBUI_SECRET_KEY`, a static bearer token, or trusting an upstream proxy.

**Decision.** Delegate authentication to an upstream auth proxy. The header
name is configurable (`AUTH_HEADER`); the tracker checks presence (optional)
and logs the identity. No JWT verification, no token storage, no roles.

**Rationale.** The deployment already sits behind an authenticated proxy. Not
re-implementing SSO keeps the tracker decoupled from Open WebUI's secrets and
auth model, avoids a second source of session truth, and shrinks the security
surface.

**Consequences.**

- The tracker trusts its network path; exposing it directly lets clients spoof
  the header. Must be bound internally or strictly proxied.
- No per-user authorization: every authenticated caller sees all data.
  **Superseded by [D33](#d33-identity-scopes-data-to-the-callers-own-user):
  an identity now restricts the caller to their own user.** The delegation of
  *authentication* to the proxy is unchanged.
- If Open WebUI JWT verification is ever wanted, it can be added as a second
  middleware mode without changing the API.

---

## D9. Timezone-aware bucketing, computed in Postgres

**Context.** Day/hour buckets could be UTC-fixed, bucketed client-side, or
computed in the database using a request timezone.

**Decision.** Bucket in Postgres using `to_timestamp(created_at) AT TIME ZONE
$tz`, with `tz` supplied per request (default `DEFAULT_TIMEZONE`, validated in
Go via `time.LoadLocation`). Bucket labels are strings (`YYYY-MM-DD`,
`YYYY-MM-DDTHH:00`).

**Rationale.** The database already holds the timestamps; doing the shift there
avoids a second full pass in Go and keeps grouping consistent with aggregation.
Validating in Go turns a bad zone into a `400` instead of a query error.

**Consequences.**

- Consumers receive pre-formatted bucket labels, not timestamps; charts treat
  them as categories (correct for calendar bucketing, but no automatic
  sub-day interpolation).
- DST transitions are handled by Postgres's `AT TIME ZONE`, which is what
  operators expect.
- Changing the timezone requires a new request (no client-side rebucketing).

---

## D10. Flexible time inputs

**Context.** API consumers range from `curl` to a browser to scripts.

**Decision.** Accept Unix seconds, RFC 3339, or `YYYY-MM-DD` for `from`/`to`.
Date-only `to` is extended to the last second of that day.

**Rationale.** Lowers friction: humans can type `?from=2026-09-01`, scripts can
pass epochs, and dashboards can pass exact instants. The inclusive-end-of-day
semantics match the intuitive meaning of "to this date".

**Consequences.**

- Ambiguity is resolved by format detection (all-digits = epoch), which is
  documented in [api.md](api.md).
- The range is inclusive on both ends.

---

## D11. Missing cost is zero, not an error

**Context.** Not every provider/proxy reports `cost`; rows without it could be
rejected, surfaced, or treated as zero.

**Decision.** Treat missing/non-numeric cost as `0`, while always counting
tokens. Non-numeric values are filtered by `json_typeof(...) = 'number'` before
casting.

**Rationale.** Rejecting rows would understate usage and make the dashboard
fragile across heterogeneous providers. Zero-with-tokens is honest ("we know
the tokens, not the price") and never breaks aggregation.

**Consequences.**

- Total cost may be lower than the true spend when some providers omit cost.
  This is a documented caveat, not a bug.
- A future "coverage" indicator (share of messages with cost) could make the
  gap visible.

---

## D12. Containerized dev stack with a mock Open WebUI database

**Context.** Local development required a host Go/Node toolchain and a
reachable Open WebUI Postgres with real data. Neither is guaranteed, and real
usage data is sensitive and hard to shape for edge cases.

**Decision.** `compose.dev.yaml` runs Postgres with a mock Open WebUI schema
(`dev/db/initdb/`), the API under `air`, and Vite, all with bind-mounted
source. Pretend data is created by SQL functions in a separate `mock` schema
(`mock.seed`, `mock.add_message`, `mock.reset`), driven by `Makefile` targets.

**Rationale.** SQL functions keep the mock self-contained in the database
image: no seed binary, usable from any `psql`, and the tracker itself stays
read-only (D3). Deterministic seeding with deliberate edge cases (aliases,
string cost, missing cost, `NULL` model) exercises the extraction SQL; it
found the `groupBy=user` `GROUP BY` bug on first run. Polling watchers are
used because inotify does not cross macOS bind mounts reliably.

**Consequences.**

- The mock schema duplicates part of Open WebUI's schema and must be updated
  when the tracker reads new columns.
- `air` (`github.com/air-verse/air`) is a dev-image dependency only; it is not
  in `go.mod` or the runtime image.
- The seeded DB is a natural fixture for SQL tests (open question 6).

---

## D13. Build toolchain: Go 1.27

**Context.** Images were built with Go 1.23, which is out of support, and
current `air` requires Go ≥ 1.26.

**Decision.** Build (production and dev) with `golang:1.27-alpine`. Keep
`go 1.23` in `go.mod` as the minimum language version.

**Rationale.** Supported toolchain with security fixes, no code changes
required. Raising the `go.mod` directive is a separate step taken only when a
newer language or stdlib feature is needed.

**Consequences.** Runtime image grew from ~13.7 MB to ~14.6 MB. The `go.mod`
directive was later raised to 1.25 by D14.

---

## D14. Dependency refresh (October 2026)

**Context.** Vite 5 was out of support, Node 22 in maintenance, and pgx and
ECharts a major/minor line behind.

**Decision.** Upgrade to Node 24 (build and dev images), Vite 8 with
`@sveltejs/vite-plugin-svelte` 7, ECharts 6, and pgx 5.11. TypeScript stays on
5.x because `svelte-check` does not support TypeScript 7.

**Rationale.** Supported versions with security fixes; no application code
changes were needed.

**Consequences.**

- pgx 5.11 requires Go 1.25, so the `go.mod` directive moved from 1.23 to
  1.25 (supersedes the "keep 1.23" part of D13).
- Vite 8 bundles with Rolldown; config keys under `build.rollupOptions` are
  now `build.rolldownOptions` if chunking is ever customized.
- The frontend bundle grew ~15 KB gzipped with ECharts 6.

---

## D15. Second refresh: TypeScript 6, Postgres 18, Debian 13, cross-builds

**Context.** An audit after D14 found TypeScript one supported major behind
(`svelte-check` supports 6, not 7), the mock DB on Postgres 17, the runtime
on Debian 12 distroless, and stale `golang.org/x/*` indirect deps. The
Dockerfile also built non-native targets under emulation and rebuilt Go on
any repository change.

**Decision.**

- TypeScript 6; `web/src/vite-env.d.ts` references `vite/client` so side-effect
  CSS imports type-check (TS 6 checks them by default).
- Mock DB on `postgres:18-alpine`. The data volume mounts at
  `/var/lib/postgresql`, as the 18+ image requires.
- Runtime on `distroless/static-debian13:nonroot`.
- `golang.org/x/sync` and `golang.org/x/text` at latest, which raises the
  `go.mod` directive to 1.26 (still a supported release).
- Dockerfile: build stages on `$BUILDPLATFORM` with Go cross-compilation,
  targeted `COPY`, and cache mounts.

**Consequences.**

- Existing dev DB volumes from Postgres 17 are incompatible; `make nuke` once.
- Node stays on 24 until 26 enters LTS (2026-10-28); 24 enters maintenance
  on 2026-10-20.
- Base images use floating minor tags (`node:24-alpine`, `golang:1.27-alpine`);
  pinning digests would need automated updates (e.g. Renovate).

---

## D16. Runtime `BASE_PATH` via `<base href>`

**Context.** Operators want to host the tracker under a path of an existing
host (typically Open WebUI's), e.g. `/cost/`, behind the same proxy.

**Decision.** A `BASE_PATH` environment variable, applied at runtime. The Go
server mounts its mux under the prefix with `http.StripPrefix`. The frontend is
built with relative URLs (`base: './'`) and calls `api/...` relatively; the
server injects `<base href="{BASE_PATH}/">` into `index.html` at startup.

**Rationale.** One image works under any prefix; no rebuild or build arg. The
`<base>` tag makes relative URLs resolve correctly from any path depth, which
plain relative URLs alone would not. Keeping the prefix in the request (rather
than requiring the proxy to strip it) makes redirects and logs unambiguous.

**Consequences.**

- `BASE_PATH` is strictly validated (unreserved URL characters only) and
  invalid values are fatal, because it is embedded in HTML.
- The proxy must forward the prefix unchanged.
- Any future absolute URL in the frontend would break prefixed hosting; keep
  URLs relative.
- Same-origin hosting shares `localStorage` with Open WebUI; tracker keys are
  namespaced (`costTracker.*`).

---

## D17. Open WebUI design language with Tailwind v4

**Context.** The original UI used a custom dark theme with large cards. The
tracker is used alongside Open WebUI and should feel like part of it. Open
WebUI (Svelte 5 + Tailwind v4) now ships an admin Analytics page with an
established look for exactly this kind of data.

**Decision.** Restyle the dashboard after Open WebUI's Analytics page using
Tailwind CSS v4 (`@tailwindcss/vite`) with Open WebUI's gray scale and font
stack, class-based dark mode, and Open WebUI's `localStorage.theme` values.
Keep ECharts, restyled to Open WebUI's chart look (thin lines, Tailwind-500
palette, small tooltip), with an HTML legend. Remove the "top by cost" bar
chart in favor of a cost-share column in the sortable table. Add the custom
date range.

**Rationale.** Tailwind lets Open WebUI's class patterns be reused nearly
verbatim and kept in sync; it is a build-time dependency and emits ~4 KB of CSS
(gzipped). ECharts keeps stacked areas, tooltips, and zoom for little code; a
hand-rolled SVG chart (as Open WebUI uses) would save ~180 KB gzipped but
require reimplementing those.

**Consequences.**

- Supersedes the "no CSS framework" note formerly in
  [frontend.md](frontend.md).
- Theme sharing with Open WebUI only works same-origin (D16).
- No model/user avatars yet; Open WebUI's image endpoints need its auth and
  origin (see open questions).
- UI strings are English only; Open WebUI is localized.

---

## D18. Chats are only reported as a distribution

**Context.** `groupBy=chat` listed every chat id with its cost and tokens.
Chat ids are stable handles to individual conversations; a cost dashboard that
lists them invites tracing specific conversations, which is a privacy concern
and rarely the question being asked. The useful question is how spend is
distributed: many cheap chats, or a few expensive ones?

**Decision.** Remove `groupBy=chat`. Add `GET /api/chat-distribution`, which
aggregates per chat inside Postgres and returns only summary statistics
(mean, median, p90, p99, max, top 1%/10% share) and a histogram on a 1-2-5 log
scale, for cost or tokens. The UI's "Per chat" view shows the histogram,
statistics, and a bucket table.

**Rationale.** Aggregating in SQL keeps chat ids inside the database (and
matches D5). Log-scale bins suit long-tailed per-chat spend; fixed 1-2-5 edges
are readable and comparable across ranges. The concentration figures answer
"is spend driven by a few heavy chats" directly.

**Consequences.**

- Breaking API change: `groupBy=chat` now falls back to `model`.
- Buckets with very few chats, and `max`, still describe individual chats'
  totals, without identifying them. A minimum bucket size (suppressing or
  merging small buckets) could be added if that matters (open question).
- The per-user view still shows per-user totals by name; that is a separate,
  deliberate choice.
- A chat's value is limited to the selected range.

---

## D19. Client-side routes as real paths

**Context.** View and filters lived only in component state (plus
`localStorage`). Reload returned to the last-saved view, Back left the app,
and links could not point at a specific view or range.

**Decision.** Map state to real paths (`models`, `users`, `days`, `chats`)
and query parameters, via a ~100-line History-API module instead of a router
dependency. View, period, and metric changes push history entries; date edits
and sorting replace. The root resumes the last-used route. (History entries
superseded by D30: every change replaces.)

**Rationale.** Paths read better than hash fragments and the backend already
serves `index.html` for unknown paths under `BASE_PATH` (D16), so no server
change was needed. Four routes and a few parameters do not justify a router
library.

**Consequences.**

- URLs are shareable, bookmarkable, and survive reload.
- New view state that should survive reload belongs in `lib/route.ts`.
- Legend selection (`selected`) is intentionally not part of the URL.
- Unknown paths are not errors; they resume the last route.

---

## D20. Test strategy

**Context.** All verification had been manual (type checks, API probes,
browser runs). Several bugs were only found by hand: the `groupBy=user`
`GROUP BY` error, access logs reporting every status as `200`, `null` instead
of `[]`, and a UI crash on view switches.

**Decision.** Three suites, all run in containers by `make test`:

- **Go unit tests**, standard library only: time parsing, series folding,
  config/`BASE_PATH` validation, histogram edges, router/SPA/middleware via
  `httptest` and `fstest.MapFS` with a nil store.
- **Go SQL tests** against real Postgres (`TEST_DATABASE_URL`): a throwaway
  database per run with the dev mock schema and a small hand-checkable fixture
  file; exact assertions on every store query, including aliases, malformed
  values, timezone bucketing, and the chat distribution.
- **Frontend unit tests** with Vitest (dev dependency) in Node: route
  parse/format, formatting, bucket labels.

**Rationale.** All aggregation is SQL (D5), so SQL tests against Postgres give
the most confidence; mocks would not catch Postgres semantics such as the
`GROUP BY` error. Reusing the dev mock schema and compose database avoids a
testcontainers dependency. Vitest shares Vite's config and needs no DOM
library once logic lives in plain `.ts` modules.

**Consequences.**

- New dev dependency: `vitest`.
- The mock schema is now load-bearing for tests; it must track the columns the
  tracker reads (already required by D12).
- Writing the tests found two more bugs: the access log never recorded the
  user (the identity was attached to an inner request context), and lenient
  `Date` parsing let malformed bucket labels render as times.
- No browser end-to-end tests or CI yet (open questions).

---

## D21. Stacked bars for usage over time

**Context.** D17 used Open WebUI's style of thin stacked lines with faint
fills. Usage is event-based (requests and their cost per period); lines imply
a continuous quantity and interpolate across periods with no activity, and
the category axis only contained periods with data.

**Decision.** Render the over-time chart as stacked bars, and fill the x-axis
with every day/hour in the range so empty periods show as gaps.

**Rationale.** Bars encode "amount in this bucket", which is what the data
is; stacking keeps per-series composition and the total. A complete axis keeps
spacing proportional to time.

**Consequences.**

- Departs from Open WebUI's line charts; palette, tooltip, and legend
  behavior stay the same.
- Bucket generation must match Postgres' `AT TIME ZONE` labels; it relies on
  the request `tz` being the browser's timezone.

---

## D22. Self-probing container healthcheck

**Context.** The distroless runtime has no shell, `curl`, or `wget`, so no
`HEALTHCHECK` was possible. `/api/health` also sat behind the `AUTH_HEADER`
check, so any probe without an identity got `401`, and Podman's default OCI
build format silently drops `HEALTHCHECK`.

**Decision.** `tracker healthcheck` requests the process's own
`/api/health` (from `LISTEN_ADDR` and `BASE_PATH`) and exits `0`/`1`; the
image declares it as `HEALTHCHECK` and `docker-compose.yaml` repeats it.
`/api/health` is exempt from the auth check and bounds its database ping to
2 s. `make image` builds with `--format docker` under Podman.

**Rationale.** Reusing the binary adds no files or dependencies to the image
and keeps the probe in sync with configuration. Health exposes only up/down,
so exempting it from auth costs nothing and is what probes need.

**Consequences.**

- "Healthy" includes database reachability. Fine for Docker/compose status;
  orchestrators with restart-on-failure liveness probes should probe
  readiness instead (documented in [configuration.md](configuration.md)).
- Anyone who can reach the port can learn whether the service and its
  database are up.

---

## D23. Split database connection variables

**Context.** Only `DATABASE_URL` was supported. Operators often keep the
password in a separate secret, URL-escaping passwords is error-prone, and Open
WebUI already defines split variables (`DATABASE_TYPE`, `_HOST`, `_PORT`,
`_USER`, `_PASSWORD`, `_NAME`) plus `DATABASE_SCHEMA`, which the tracker
ignored, so Open WebUI installs on a non-`public` schema could not work.

**Decision.** Accept Open WebUI's variable names. `DATABASE_URL` is the base
and each split variable that is set overrides that component; values are
URL-escaped. Add `DATABASE_SSLMODE`. Map `DATABASE_SCHEMA` to the
`search_path` runtime parameter. Reject non-Postgres `DATABASE_TYPE` or URL
schemes at startup.

**Rationale.** Same names mean Open WebUI's config can be reused verbatim.
Per-component override is a superset of Open WebUI's all-or-nothing rule and
enables URL-plus-secret setups. `search_path` keeps all SQL unqualified rather
than threading a schema through every query.

**Consequences.**

- If Open WebUI has `DATABASE_URL` plus only *some* split variables (which
  Open WebUI ignores), the tracker applies them; configurations diverge only in
  that unusual case.
- Keyword/value DSNs cannot be combined with split variables (explicit error).
- The dev stack connects via the split variables; tests use a URL.

---

## D24. Model names and images from the database

**Context.** Model rows showed raw ids (`~anthropic/claude-haiku-latest`)
while Open WebUI shows display names and profile images. Both live in Open
WebUI's `model` table: `name`, and `meta.profile_image_url`, usually a base64
`data:` URL.

**Decision.** Label models with `model.name` via a LEFT JOIN, falling back to
the id for deleted, unregistered or unnamed models. Serve images from
`GET /api/model-image?id=`, decoding `data:` URLs only, and only when the
bytes sniff as PNG, JPEG, WebP or GIF.

**Rationale.** Considered loading images from Open WebUI's own
`/api/v1/models/model/profile/image` in the browser: it needs a configured
Open WebUI URL, same-site hosting and a signed-in Open WebUI session. Reading
the database needs none of that and works however the tracker is hosted.
Remote image URLs are not followed or redirected to (no third-party requests
on the viewer's behalf), and SVG is refused since it can carry script. `meta`
is parsed in Go, so one malformed row cannot fail the query.

**Consequences.**

- Names reflect the current `model` entry, not the name at request time.
- Models with a remote or SVG image, or a `/static/...` path, show a
  placeholder where Open WebUI would show the image.
- Each model row costs one image request (cached `private, max-age=300`,
  with an ETag); a 404 for models without an image is expected.
- Duplicate `model` names collide in the legend; selection uses series keys,
  so only the labels are ambiguous (see open question 9).

---

## D25. Read-only database sessions

**Context.** The tracker only reads, but nothing stopped a bug from writing
to Open WebUI's database, and operators may connect with Open WebUI's own
(read-write) credentials.

**Decision.** Set `default_transaction_read_only=on` as a startup parameter
on every pool connection, after parsing the DSN so it cannot be turned off
there. Recommend a `SELECT`-only role as the real boundary.

**Rationale.** Zero cost, enforced by Postgres, and works with any role. It
is not a security control on its own (a session can `SET` it back), hence
the role recommendation.

**Consequences.** Any write the tracker attempts fails with `25006`; a test
asserts this. Read replicas, which are read-only anyway, are unaffected.

---

## D26. Grafana-style time ranges

**Context.** The period select offered four presets and a custom pair of
date inputs: no calendar-aligned ranges ("previous month"), no time of day,
no quick way to step through history.

**Decision.** Replace it with a Grafana-style picker and expressions
(`now-7d`, `now/M`, absolute dates/times), stored as `from`/`to` in the URL.
Implemented in-house (no date library): parsing, rounding, shifting and
zooming are ~200 lines with unit tests. This is a breaking URL change:
`period=` links are no longer understood (they fall back to the default
range), superseding the range part of D19.

**Rationale.** Grafana's model is familiar to the operators this tool is
for, and relative expressions keep bookmarks meaningful ("last 7 days" stays
relative). Resolving in the browser keeps the API unchanged (it still
receives instants).

**Consequences.**

- Absolute times with seconds make long URLs (`2026-01-01+12%3A00%3A00`).
- Ranges shorter than the server's hour buckets render as one bar.
- Week start is fixed to Monday, not locale-dependent.

---

## D27. Sidebar link injected via Open WebUI's loader.js

**Context.** Users should be able to reach the dashboard from Open WebUI. The
chat UI is a Svelte SPA served as a bare HTML shell, so the link cannot be added
to the served HTML; it must be inserted into the rendered DOM. The tracker and
Open WebUI share an origin (D16) behind one reverse proxy.

**Decision.** Add a "Cost" entry to Open WebUI's sidebar from a script served by
the tracker. The reverse proxy rewrites Open WebUI's `/static/loader.js` — which
upstream ships empty as a customization hook — to `{BASE_PATH}/owui/link.js`. The
script is an ordinary embedded static asset (`web/public/owui/link.js`); the
existing static handler renders a generic `__BASE_PATH__` token
(`internal/api/assets.go`) so it needs no bespoke route or per-file code. It
inserts the entry after the pinned menu items (plus an icon-only variant in the
collapsed rail), re-inserts it on DOM changes, and forces a full navigation with
`rel="external"`. See [integration.md](integration.md).

**Rationale.** Overriding `loader.js` needs no response-body rewriting (which
stock Caddy cannot do), no Open WebUI image or source changes, and no extra
service: Open WebUI already loads the file on every page. The tracker already
serves the same origin, so the script is just one more static asset. Rendering
the base path as a token keeps `BASE_PATH` configurable (D16) without a
dedicated handler, and the token can be reused by any future asset. Inserting
into the DOM client-side is the only option for an SPA whose shell contains no
link target.

**Consequences.**

- Couples the tracker to Open WebUI's sidebar markup (`#sidebar`,
  `#pinned-menu-items-list`, the collapsed rail's toggle button) and to
  `/static/loader.js` remaining an empty override point; an upstream change may
  require updating `web/public/owui/link.js`.
- Assets using `__BASE_PATH__` are rendered once at startup and served
  `no-cache`; Vite's content-hashed `assets/` tree is left untouched.
- The integration assets are **public** (narrowed to known files by D31): `{BASE_PATH}/owui/*` is exempt from the
  `AUTH_HEADER` check (like `/api/health`), because the script is inert static
  JS and a subresource should not depend on the SSO proxy forwarding headers.
  This is a deliberate, narrow exception to D8 — the dashboard and API still
  require the header.
- Rejected alternatives: a Caddy response-body rewrite plugin (extra Caddy
  build), having the tracker proxy Open WebUI's `GET /` (new runtime dependency
  and failure mode), mounting a patched `index.html` (drifts on upgrade), and a
  dedicated per-asset embed/handler/route (the original implementation — correct
  but not reusable).

---

## D28. Default to the caller's own usage

**Context.** Most visitors want their own spend first. The tracker knows the
caller only through the auth proxy header (D8), whose value is typically an
email, while usage rows carry Open WebUI user ids.

**Decision.** Add a `user` filter to the aggregation endpoints (applied in the
shared CTE) and `GET /api/me`, which maps the `AUTH_HEADER` value to a
`"user"` row by id or case-insensitive email. The dashboard defaults the
filter to that user; "All users" is one click away and is kept in the URL as
`user=all`. When nothing maps, the default is all users.

**Rationale.** Reuses the existing identity without handling credentials. A
URL without `user` meaning "me" keeps links short and makes a shared link show
the recipient's own view, which matches the intent of the default.

**Consequences.**

- Not an authorization boundary: anyone can still select any user or all
  users (D8 unchanged). **Superseded by [D33](#d33-identity-scopes-data-to-the-callers-own-user):
  the filter is now enforced server-side; the parts of this decision about the
  `user` URL parameter and the picker apply only to unscoped (admin) callers.**
- Identity headers that are neither an id nor an email (usernames) never map;
  configure an email header to get the default. **Superseded by D33: an
  unmapped identity is now a `403` on the data endpoints, not a fall-back to
  all users.**
- The user filter is a native select; very large user lists may need a
  searchable picker (open question 15).

---

## D29. Dashboard shown inline in Open WebUI

**Context.** The sidebar link (D27) navigated away from Open WebUI, leaving no
in-app way back.

**Decision.** A plain click on the sidebar entry opens the dashboard in a
same-origin `<iframe>` fixed over Open WebUI's content area, right of
`#sidebar`. Any Open WebUI navigation (URL change, another sidebar link)
closes it. Narrow screens and modified clicks keep the full navigation, and
the tracker shows a back link when it was reached that way.

**Rationale.** The sidebar stays the way back without touching Open WebUI's
routes or components. The iframe lives outside Svelte's DOM, so Open WebUI's
re-renders cannot remove it, and the tracker needs no changes to run inside
it (same origin: theme and `localStorage` are shared). Pushing an Open WebUI
URL or route for the dashboard was rejected: SvelteKit owns its history and
would 404 or fight a foreign route.

**Consequences.**

- More coupling to Open WebUI's layout: the sidebar's geometry, its resize
  handle, and its overlay `z-index`es (see
  [integration.md](integration.md#upstream-coupling)). Checked against a
  running Open WebUI v0.12.2; that check found the iframe covering the resize
  handle's grab area, so the view starts right of `#sidebar-resizer`.
- The inline view has no Open WebUI URL, so the open state cannot be linked.
  It does have a history entry (D30), so Back, Forward and reload work.
- A proxy denying framing (`X-Frame-Options: DENY`) breaks the inline view.

---

## D30. URL changes replace history

Supersedes the push/replace split of D19.

**Context.** With the inline view (D29) the dashboard's iframe shares Open
WebUI's session history, so each pushed view or range change was one more
Back press before leaving the dashboard. Standalone, Back walked through
filter states rather than back to where the user came from.

**Decision.** The dashboard always uses `history.replaceState`; it never
pushes. The `popstate` handler is removed, since the dashboard creates no
same-document entries to return to. Inline, opening the dashboard pushes a
single entry onto Open WebUI's history, at the same URL with a marker in its
state, so the dashboard as a whole is one step: Back closes it.

**Rationale.** Back should mean "back from the cost analytics". The URL
still carries the full state, so reload, bookmarks and shared links work as
in D19.

**Consequences.**

- Back/Forward cannot step between dashboard views or ranges; the time
  picker's shift buttons and the tabs cover that.
- Inline, Back closes the dashboard and stays on the Open WebUI page that
  was underneath; Forward and reload reopen it.
- The pushed entry copies SvelteKit's history index (`sveltekit:history`),
  more coupling to Open WebUI internals. Without the index, SvelteKit would
  update only the URL when you return to the entry, and the page would not
  change.
- Chrome's back button skips entries pushed without a user gesture, so the
  push happens in the click handler.

---

## D31. Auth by route; public assets are a fixed set

Refines D27 and D22.

**Context.** Auth exemption was a path-prefix check in middleware, separate
from routing. Unauthenticated requests for any path under `owui/` passed the
check and fell through to the SPA, which answered with `index.html`. Missing
files with an extension also got `index.html` with `200`.

**Decision.** A public mux registers exactly `GET /api/health` and
`GET /owui/{name}`; every other request goes to the main mux behind
`requireAuth`. `{name}` is looked up in a table of the files under
`web/public/owui/` built at startup, with no fallback. The SPA fallback only
applies to extensionless paths. In-memory assets get an `ETag`, and every
response gets `nosniff` and `frame-ancestors 'self'`.

**Rationale.** When the router decides what is public, the exemption cannot
diverge from what is actually served, whatever the path encoding. A lookup
table cannot be traversed. The ETag lets every Open WebUI page load revalidate
`link.js` with a `304` instead of downloading it.

**Consequences.**

- Without the header, only `/api/health` and the files directly in
  `web/public/owui/` are reachable; other public paths return `401` or `404`.
- A new public asset has to be a file directly under `web/public/owui/`, or
  a new public route.
- Embedding the tracker in a frame from another origin is now refused by the
  browser.

---

## D32. GitHub Actions builds and publishes multi-arch images

Refines D20.

**Context.** Images were only built locally with `make image`. There was no CI
and no published image.

**Decision.** `.github/workflows/image.yml` runs `make test` (Go SQL tests
against the mock Postgres, plus Vitest), then builds `linux/amd64` and
`linux/arm64` with Buildx. Pushes to `main` and `v*` tags publish to
`ghcr.io/<owner>/<repo>`, authenticated with `GITHUB_TOKEN`. Pull requests
build without pushing. Tags: `latest` (default branch), `sha-<short>`, and
`X.Y.Z`/`X.Y` for version tags. Layers are cached with `type=gha`.

**Rationale.** The Dockerfile already cross-compiles only the Go binary, and
the final stage has no `RUN`, so a multi-arch build needs no QEMU. CI reuses
the `Makefile` targets, so local and CI verification stay the same. GHCR needs
no extra secrets.

**Consequences.**

- `go vet` and Go unit tests run once per target platform, natively.
- A new GHCR package is private until its visibility is changed in the
  package settings.
- The `--mount=type=cache` caches do not persist across runs; the GHA layer
  cache covers most of that.

---

## D33. Identity scopes data to the caller's own user

Supersedes the "no per-user authorization" consequence of
[D8](#d8-auth-delegated-to-an-upstream-proxy-via-a-configurable-header) and the
"not an authorization boundary" framing of
[D28](#d28-default-to-the-callers-own-usage).

**Context.** The tracker is deployed to users who should see their own usage
only. D28 defaulted the dashboard to the caller's own usage, but the
restriction was purely cosmetic: any caller could select any user or all
users, and an identity that mapped to no user silently fell back to everyone's
data. The auth proxy header reliably carries the caller's Open WebUI user id
or email.

**Decision.** Resolve the identity to an Open WebUI user (id, else
case-insensitive email — the existing `UserByIdentity` mapping) once per
request, in a `resolveScope` middleware in front of the data endpoints
(`summary`, `usage`, `chat-distribution`, `models`, `users`), and restrict
every query to that user via the existing `Filter.UserID`:

- The enforced user id replaces the `user` query parameter; a `user` that
  differs from the caller's own is a `403` rather than a silent override, so
  misrouted requests fail loudly.
- An identity that maps to no user is a `403`, never a fall-back to all users
  (which would leak everyone's usage to a typo or a removed account).
- `/api/me` gains `scope: "self" | "all"` so the dashboard can adapt: it hides
  the user filter and the users column/stat while scoped. Response
  `range.user` echoes the enforced id, so stale-response checks ignore the
  parameter when scoped.
- Without an identity (`AUTH_HEADER` unset, or the header absent while not
  required) nothing changes: open, unscoped mode for isolated networks.
- `meta`, `me` and `model-image` stay unscoped: they carry no usage data.

**Rationale.** The identity was already trusted for logging and defaulting
(D8, D28); using it for enforcement adds no new trust and no credentials
handling. The per-request mapping is one indexed lookup. Rejecting mismatched
`user` values with `403` was chosen over silently overriding so that broken
links and clients surface instead of showing the caller someone else's data
under a wrong label.

**Consequences.**

- Per-user totals by name (deliberately kept in D18) are visible only to the
  caller themselves while self-scoped; D34 allows `cost` group members to view
  all users.
- `/api/users` and `/api/models` are scoped too, so filter menus no longer
  leak which other users exist.
- Deployment requires the proxy header to carry an id or an email present in
  the `"user"` table; anything else leaves the dashboard answering `403`.
- Authenticated callers are self-scoped; group-based all-user access is added
  by D34.

---

## D34. Open WebUI `cost` group grants all-user visibility

Supersedes D33's self-only authorization decision for members of the `cost`
group, and resolves open question 16.

**Context.** Some authenticated users need to review usage across the
deployment, while the default must remain limited to the caller's own usage.
Open WebUI already stores groups and direct group membership in `"group"` and
`group_member`.

**Decision.** After resolving the auth-proxy identity to an Open WebUI user,
grant `scope: "all"` when that user is directly present in `group_member` for
any group whose name is exactly `cost`. Otherwise keep `scope: "self"`. All
data endpoints use this resolved scope; `/api/me` reports it so the existing
dashboard can show the user filter to authorized callers. Unmapped identities
remain forbidden, and no group/role is trusted from a request header.

**Rationale.** Open WebUI remains the source of truth for both identity and
membership. This keeps role assignment in its existing admin UI and avoids
adding configuration or a second authorization system to the tracker.

**Consequences.**

- The database role must have `SELECT` on `"group"` and `group_member` in
  addition to the usage and label tables.
- Group names are matched exactly and membership is direct; nested groups do
  not grant access. Any `cost` group membership grants all-user visibility.
- Removing a membership takes effect on the next request. The tracker does not
  cache authorization or group data.
- Members may query all users or filter to any user; non-members continue to
  receive `403` for a different `user` parameter.

---

## Open questions

Tracked as potential future work; none are required for the MVP.

1. **Pricing fallback.** Should there be a `prices.json` catalog (or table) for
   models whose `usage.cost` is absent? Would extend D2, not replace it.
2. **BYOK / upstream breakdown.** `usage.is_byok` and `usage.cost_details` are
   stored but unused. A cost-type split (platform vs upstream) could be added.
3. ~~**Pagination / caps for `groupBy=chat`.**~~ Obsolete: chat grouping was
   removed in D18. Formerly: add a `rows_limit` or pagination before chat-level grouping is used at
   scale.
4. ~~**Custom date range UI.**~~ Done in D17.
5. **Server-side series limit.** `MAX_SERIES` only folds the response; the
   query still returns all buckets. A SQL-side cap (or a second query for only
   the top keys) may be needed at high cardinality.
6. ~~**Tests.**~~ Unit, SQL, and frontend unit tests added in D20; CI in D32.
   Remaining: browser end-to-end tests (Playwright).
7. **Schema-drift detection.** A startup check for the expected `chat_message`
   columns would turn a cryptic query error into a clear message after an
   upstream migration.
8. ~~**Container healthcheck.**~~ Done in D22.
9. **Duplicate display names.** Time-series legends use row labels; two users
   or models with the same display name are indistinguishable in the chart
   (selection is by key, so it still works).
10. **Avatars.** Model images done in D24. User images
    (`"user".profile_image_url`) could be served the same way.
11. **i18n.** Open WebUI is localized; the tracker is English only.
12. **Small-bucket suppression.** The chat distribution could merge or hide
    buckets below a minimum chat count (k-anonymity style), see D18.
13. **End-to-end tests.** Playwright for routing/legend/view switching, run in
    the D32 workflow.
14. **Sidebar-injection coverage.** The `owui/link.js` DOM insertion and
    inline view (D27, D29) were checked manually against a running Open
    WebUI v0.12.2 (see [integration.md](integration.md#upstream-coupling));
    there is no test that fails when Open WebUI changes its sidebar. A
    Playwright run against the `ghcr.io/open-webui/open-webui` image behind
    the documented proxy would cover it.
15. **User picker at scale.** The user filter is a native select of every user
    with usage in the range; deployments with hundreds of users may want a
    searchable combobox. Largely moot for self-scoped callers since D33 (no
    picker); still relevant for `cost` group members.
16. ~~**Admin scope via the proxy.**~~ Resolved by D34: direct membership in
    the Open WebUI group named exactly `cost` grants all-user scope, with the
    existing dashboard user filter and `/api/users` available to members.
