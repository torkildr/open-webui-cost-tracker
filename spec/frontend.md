# Frontend

A single-page dashboard built with **Svelte 5 + Vite + Tailwind CSS v4 +
Apache ECharts**, compiled to static files in `web/dist` and embedded in the Go
binary. There is no separate web server; a small history-API router
(`lib/route.ts`, no dependency) maps URLs to view state.

## Design language

The UI deliberately mirrors Open WebUI's admin **Analytics** page
(`src/lib/components/admin/Analytics/Dashboard.svelte` upstream) so it feels
native when linked from, or hosted next to, Open WebUI. See
[decisions.md](decisions.md#d17-open-webui-design-language-with-tailwind-v4).

| Element        | Convention (Tailwind classes as used by Open WebUI)                             |
| -------------- | ------------------------------------------------------------------------------- |
| Palette        | Open WebUI's zero-chroma `gray-50`…`gray-950` (incl. `gray-850`), in `app.css`. |
| Page           | `bg-white` / `dark:bg-gray-900`, body text `gray-700` / `dark:gray-100`.        |
| Font           | Open WebUI's stack (`-apple-system`, `Inter`, …); no bundled web font.          |
| Heading        | `text-sm font-medium text-gray-900 dark:text-white`.                            |
| Section labels | `text-xs text-gray-600 dark:text-gray-400`.                                     |
| Controls       | Borderless, transparent, right-aligned `text-xs` native `<select>`/date inputs. |
| Stats          | Inline row: value `text-gray-900 dark:text-gray-300`, label in `gray-500`.      |
| Tables         | `text-xs` rows, uppercase headers, `border-b-[1.5px] border-gray-50 dark:border-gray-850/30`, hover tint, `#` index column, sortable headers with chevrons. |
| Charts         | Stacked bars for usage over time (D21), Tailwind-500 palette, no gridlines but faint dashed value lines, small bordered tooltip. |
| Footnote       | `ⓘ` note, `text-xs text-gray-500`, right-aligned.                               |

Cost is the one deliberate departure: the range total is shown large
(`text-3xl`) because it is what the tracker adds over Open WebUI's own
analytics.

## Theme

`index.html` contains an inline script that runs before first paint:

- Reads `localStorage.theme` with Open WebUI's values: `system` (default),
  `light`, `dark`, `oled-dark` (overrides `--color-gray-800…950` with
  near-black, as Open WebUI does), `her` (treated as light). Unknown values are
  dark, matching Open WebUI.
- Sets `dark`/`light` on `<html>`; Tailwind's `dark:` variant is class-based.
- Re-applies on system preference changes and on `storage` events, so a theme
  change in an Open WebUI tab is picked up live.

`localStorage` is per origin. The theme is only shared with Open WebUI when the
tracker is served from the same origin, e.g. under a path via `BASE_PATH`
(see [configuration.md](configuration.md#base_path)). Otherwise the system
preference applies.

`lib/theme.svelte.ts` observes the `<html>` class and exposes the concrete
chart colors (ECharts renders to canvas and cannot read CSS variables; the hex
values are Open WebUI's oklch grays converted to sRGB).

## Layout

```
web/
├── index.html          # Vite entry, theme bootstrap script, mounts #app
├── package.json        # scripts: dev, build, preview, check
├── vite.config.ts      # Tailwind + Svelte plugins, base, dev proxy
├── svelte.config.js    # vitePreprocess
├── tsconfig.json
├── public/owui/link.js # Open WebUI sidebar script (__BASE_PATH__ rendered by Go; not part of the app)
├── dist/               # build output (embedded by Go; .gitkeep placeholder)
└── src/
    ├── main.ts         # mount(App, { target: #app })
    ├── app.css         # Tailwind import, Open WebUI tokens, base styles
    ├── vite-env.d.ts   # vite/client types (CSS imports)
    ├── App.svelte      # dashboard: controls, totals, chart, table
    └── lib/
        ├── api.ts          # typed fetch client
        ├── format.ts       # currency/token/bucket-label formatting
        ├── route.ts        # URL <-> view state
        ├── timerange.ts    # Grafana-style range expressions, quick ranges
        ├── timeline.ts     # all time buckets in a range
        ├── *.test.ts       # Vitest unit tests
        ├── theme.svelte.ts # reactive theme + chart colors
        ├── Chart.svelte    # ECharts wrapper
        ├── TimePicker.svelte # Grafana-style time range picker
        ├── Calendar.svelte # month range calendar for the picker
        └── ChatDistribution.svelte # "Per chat" view
```

Page structure, top to bottom:

1. Header: "Cost" title (`text-xl`), preceded by a back chevron when the
   page was opened from Open WebUI as a page (not inline in its iframe) and
   `document.referrer` is same-origin outside the base path; the time picker
   (see [Time picker](#time-picker)) and the metric select; a small spinner while
   loading. Below it, view tabs (`Models`, `Users`, `Days`,
   `Chats`) in Open WebUI's workspace tab style. Tabs are links to the view's
   route (so they open in a new tab, or can be copied); a plain click
   switches in place and resets the sort.
2. Headline (see [Headline](#headline)): a scope line (the user filter), the cost, then the
   inline stats row: requests, tokens (input/output in the tooltip), users,
   chats, cost per request.
3. Grouped views: time-series chart (no legend; series are identified by the
   table and the tooltip), then the breakdown table (`#`, name, cost, cost
   share `%`, requests, tokens, users (not for `user`), chats). A footnote
   appears only when some responses had no reported cost
   (`totals.uncosted_requests > 0`), saying how many count as $0. When the
   chart has more than one series, each row shows its series' color dot (rows
   folded into `other` show Other's), and clicking a row focuses that series;
   rows of hidden series are dimmed. The dot is a button, for keyboard access.
   In the model view, rows show the model's profile image
   (`/api/model-image`), or a gray placeholder when it 404s.
4. `Per chat` view (`lib/ChatDistribution.svelte`, data from
   `/api/chat-distribution`): per-chat stats (median, mean, p90, p99, max),
   a concentration sentence ("the top 10% of chats account for N% of cost"),
   a histogram (bars: chats per bucket, `No cost` bucket in gray; line: share
   of the metric per bucket on a secondary axis), and a bucket table. The
   metric selector chooses what is distributed (cost or tokens) and, in this
   view only, triggers a reload. Individual chats are never shown.

## State model (`App.svelte`)

Svelte 5 runes throughout.

| State                      | Purpose                                                        |
| -------------------------- | -------------------------------------------------------------- |
| `timeRange`                | `{ from, to }` range expressions; default `now-30d` to `now`.  |
| `refreshTick`              | Bumped by the refresh button to re-resolve and reload.         |
| `view`                     | `model \| user \| day` (sent as `groupBy`) or `chat` (distribution). |
| `metric`                   | `cost \| tokens`; client-side except in the `chat` view.      |
| `userParam`                | `Route.user`: a user id, `all`, or undefined for the default (the caller, else all users). Cleared when the caller is self-scoped (D33/D34). |
| `meRes`                    | The whole `/api/me` response; `undefined` while loading. `me` (the user) and `scoped` (`scope === 'self'`) derive from it. |
| `users`                    | Users with usage in the range (`/api/users`), for the filter menu. Not fetched while scoped. |
| `sortKey`, `sortDir`       | Table sort; client-side. Defaults: cost desc (date desc for `day`). |
| `selected`                 | Series keys selected via the table (empty = all shown); reset when `view` changes. Not in the URL. |
| `loading`, `error`, `data` | Request state and last successful response.                    |

Behavior:

- One `$effect` reloads whenever `timeRange`, `refreshTick`, `view` (or
  `metric` in the `chat` view) change. Responses from superseded requests are
  discarded.
- Until the new response arrives, the previous one is **not rendered** if it
  belongs to a different view (`range.groupBy`) or chat metric
  (`range.metric`); the spinner shows instead. Rendering, say, model rows as
  `day` buckets would feed non-dates to the axis formatter.
- `Chart.svelte` contains exceptions from `setOption`, and bucket-label
  formatting falls back to the raw label, because an exception inside a Svelte
  effect aborts the whole update batch (including URL sync).
- Ranges are resolved in the browser when a request is made (so `now` moves
  on every reload or refresh) and sent as RFC 3339 instants.
- `tz` is the browser's IANA timezone, so day/hour buckets match the viewer's
  calendar.
- The URL is the source of truth for all state except `selected` (see
  [Routing](#routing)).

## Headline

The large cost always matches what the chart shows:

- A scope line above it says whose usage it is: `All users`, `You` (the
  caller while self-scoped, D33/D34), or the filtered user's name. Outside
  the `user` view it is the [user filter](#user-filter) with a chevron —
  unless the caller is scoped, in which case it is plain text there too.
  With a table selection it continues
  `› GPT-4o and Claude Sonnet 4` (`A, B and N more` beyond two) and a
  "Show all" link.
- With a selection, the cost is the sum of the selected rows (all rows folded
  into `other` when Other is selected), followed by its share of the range
  total (`45.9% of $44.89`). Requests, tokens and cost per request are summed
  likewise (`lib/series.ts` `sumRows`); users and chats are distinct counts,
  so they are shown only when one row is selected.
- The users count is hidden whenever it is trivially 1 (a user filter, a
  scoped caller, or a selected user in the `user` view).

## User filter

The headline's scope label, backed by a transparent native select laid over
it, so a click opens the platform picker (a sheet on phones) and the label
stays where the number it qualifies is. It lists "All users", the caller ("Name (you)", from
`/api/me`), and the users with usage in the range (`/api/users`, reloaded
with the range). The caller and the selected user stay listed when they have
no usage in the range.

- **Default:** the caller's Open WebUI user when `/api/me` resolves one,
  otherwise all users. The default is not written to the URL; choosing
  "All users" while a caller is known writes `user=all`. Data requests wait
  for `/api/me` so the first load already uses the default.

- Applies to the `model`, `day` and `chat` views: requests carry `user`, and
  responses whose `range.user` differs from the current filter are not
  rendered. The `user` view ignores it (and hides the select), since it is
  itself a per-user breakdown; there the scope label is plain text.
- While a user is selected, the per-row and total "users" counts are hidden
  (always 1).
- Kept in the URL (`user`), so it survives view switches and reloads.

**Self-scoped callers** (`scope === "self"`, D33/D34) have no filter at all:
the server enforces their own user on every request, so the select and the
users column/stat are hidden, the scope label is plain `You`, `/api/users` is
not fetched, and a `user` parameter left in the URL (e.g. a bookmark from an
unscoped deployment) is dropped. Stale-response checks ignore `range.user`
while self-scoped: the echoed id is always the caller's own.

## Time picker

Modelled on Grafana's. `lib/timerange.ts` holds the logic (unit tested);
`TimePicker.svelte` and `Calendar.svelte` the UI.

Range expressions, resolved in the browser's timezone:

| Expression               | Meaning                                                          |
| ------------------------ | ---------------------------------------------------------------- |
| `now`                    | The current instant.                                             |
| `now-7d`, `now+1h`       | Offsets in `s m h d w M y` (`M` = month); several may be chained. |
| `now/d`, `now-1M/M`      | Round to the unit's start (`from`) or end (`to`); weeks start Monday. |
| `2026-01-31`             | A local day: its start as `from`, its end as `to`.               |
| `2026-01-31 12:00[:ss]`  | A local time (`T` also works); `HH:mm` as `to` means the minute's end. |

`from` must resolve before `to`.

- **Button** shows the range label: a quick range name, "Last N units" for
  `now-N<unit>` to `now`, or formatted absolute dates. Next to it: move back
  and forward by the range's length (forward is disabled when the range
  reaches now), zoom out (doubles the range; `now-7d` becomes `now-14d`), and
  refresh.
- Moving keeps whole-day ranges on whole days; a range that moves into the
  present becomes relative again (`now-<span>` to `now`).
- **Panel**: absolute From/To inputs taking any expression, with inline
  errors and Enter to apply; a calendar (two clicks pick a range of days);
  "Recently used" (last 4 applied custom ranges, `localStorage`
  `costTracker.recentRanges`); and searchable quick ranges (Last 6 hours …
  Last 1 year, Today, Yesterday, This/Previous week, month and year, "so
  far" variants). Footer shows the browser timezone. Escape or a click
  outside closes it.

## Routing

`lib/route.ts` maps between the URL and view state with the History API.
Paths are relative to `<base href>`, so everything below sits under
`BASE_PATH`.

| Path      | View                         |
| --------- | ---------------------------- |
| `models`  | By model (default)           |
| `users`   | By user                      |
| `days`    | By day                       |
| `chats`   | Per-chat distribution        |

| Query                 | Meaning                                                   |
| --------------------- | --------------------------------------------------------- |
| `from`, `to`          | Range expressions (below), both or neither; omitted for the default `now-30d`/`now`. |
| `metric=tokens`       | Omitted for `cost`.                                       |
| `user`                | User filter: an Open WebUI user id, or `all`; omitted for the default. |
| `sort`, `dir`         | Table sort; omitted when equal to the view's default. Ignored for `chats`. |

Invalid values are ignored (defaults apply). Behavior:

- Every state change **replaces** the current history entry; the dashboard
  never pushes. Back leaves the dashboard (to Open WebUI, inline or not)
  instead of stepping through views and ranges. See
  [D30](decisions.md#d30-url-changes-replace-history).
- On load at the root (or an unknown path) with no query, the last-used route
  is resumed from `localStorage` (`costTracker.lastRoute`, relative to the
  base path; namespaced because the origin may be shared with Open WebUI) and
  the URL is replaced with its canonical form.
- `document.title` follows the view (`Users · Cost · Open WebUI`).
- The server returns `index.html` for any extensionless non-file path under the base path,
  so every route survives a reload. In dev, a small Vite plugin injects the
  same `<base href>` the Go server does.

## Charts (`lib/Chart.svelte`)

A thin ECharts wrapper:

- `echarts/core` with explicit registration (`BarChart`, `LineChart`, `GridComponent`,
  `TooltipComponent`, `DataZoomComponent`, `CanvasRenderer`).
- Resizes via `ResizeObserver` on its container; disposes on destroy.
- Re-applies the option via `$effect` (`setOption(option, true)`).

### Time-series chart

`buildSeries` turns the response into `{ times, series }`;
`buildTimeOption` renders the visible series:

- Stacked **bars**, one bucket per category: usage is a count of discrete
  events per period, not a continuous signal (D21).
- The x-axis has **every** bucket in the range (`lib/timeline.ts`), with zeros
  where nothing happened, so quiet hours/days stay visible. Buckets are
  generated in the browser's timezone, which is the `tz` sent to the API;
  if a response's `range.timezone` differs, only buckets present in the data
  are shown.
- `model`/`user`: one stacked series per `series_keys` entry, named by the row
  `label` (user names, not ids). `other` is gray.
- `day`: a single series built from `rows`.
- Colors: Open WebUI's analytics palette (Tailwind 500 shades), assigned by
  position in `series_keys`, stable when series are hidden.
- No legend (neither ECharts' nor an HTML one): with the table directly
  below carrying the same names and color dots, a legend only repeated it.
  The table rows drive `selected`:
  - click focuses that series (only it is shown); clicking the sole focused
    series again shows all;
  - Shift/Cmd/Ctrl+click adds or removes the series from the selection
    (starting a selection if none); removing the last one shows all;
  - rows of unselected series are dimmed, and a "Show all" link in the
    headline clears the selection;
  - selected names missing from the current data (e.g. after a range change)
    are ignored, so a stale selection never empties the chart.
- Axis labels: `M/D` (day) or hour (hourly), via `Intl.DateTimeFormat`.
- Tooltip: date header, non-zero series sorted by value, total.
- Zoom: `inside` data zoom on Ctrl/⌘ + wheel only, so page scrolling is never
  captured. No slider.

## Formatting (`lib/format.ts`)

| Function         | Behavior                                                             |
| ---------------- | -------------------------------------------------------------------- |
| `formatCost`     | USD; 2 decimals at ≥ $1 or zero, 3 significant digits below $1.      |
| `formatTokens`   | Compact notation (`1.2M`).                                           |
| `formatInt`      | Grouped integer.                                                     |
| `formatAxisCost` | Compact axis labels (`$1.2k`, `$0.042`, `$0`).                       |
| `formatTimeBucket` | `YYYY-MM-DD` / `YYYY-MM-DDTHH:00` as local wall time; anything else returned unchanged (never throws). |
| `chatBucketLabel` | Distribution bucket labels (`No cost`, `< $0.0001`, `$0.01–0.02`, `≥ 1K`). |

## API client (`lib/api.ts`)

- Response types mirroring the Go structs, and one fetch function per endpoint.
- Requests use the **relative** URL `api/usage`, resolved against
  `<base href>` so the app works under any `BASE_PATH`.
- Throws `Error` with the backend's `error` field on non-2xx.
- Calls `/api/me`, `/api/usage`, `/api/chat-distribution` and `/api/users`; model images
  load from `/api/model-image`.

## Build, base path & dev server

- `npm run build` emits `dist/index.html` plus hashed assets with relative
  URLs (`base: './'`). The server injects `<base href="{BASE_PATH}/">` into
  `index.html` at startup, so one build works under any prefix.
- In dev, Vite's `base` and the `/api` proxy path follow `BASE_PATH`, so
  `BASE_PATH=/cost make dev` serves at `http://localhost:5173/cost/`. The proxy
  target is `API_PROXY_TARGET` (default `http://localhost:8080`; the dev compose
  sets `http://api:8080`). `VITE_USE_POLLING` enables polling file watching.
  See [architecture.md](architecture.md#development-stack).
- Verification: `npm run check` (`svelte-check`) and `npm run build` both run
  in the image build; `make check` runs `svelte-check` in the dev container.
