# Frontend

A single-page dashboard built with **Svelte 5 + Vite + Apache ECharts**,
compiled to static files in `web/dist` and embedded in the Go binary. There is
no separate web server and no client-side router.

## Layout

```
web/
├── index.html          # Vite entry, mounts #app
├── package.json        # scripts: dev, build, preview, check
├── vite.config.ts      # outDir: dist, dev proxy /api -> :8080
├── svelte.config.js    # vitePreprocess
├── tsconfig.json
├── dist/               # build output (embedded by Go; .gitkeep placeholder)
└── src/
    ├── main.ts         # mount(App, { target: #app })
    ├── app.css         # global dark theme
    ├── App.svelte      # dashboard: filters, cards, charts, table
    └── lib/
        ├── api.ts      # typed fetch client
        ├── format.ts   # currency/token formatting
        └── Chart.svelte# reusable ECharts wrapper
```

## State model (`App.svelte`)

Svelte 5 runes are used throughout.

| State      | Type                    | Purpose                                         |
| ---------- | ----------------------- | ----------------------------------------------- |
| `preset`   | `24h \| 7d \| 30d \| 90d \| custom` | Selected quick range.            |
| `groupBy`  | `model \| user \| chat \| day` | Dimension sent to `/api/usage`.          |
| `metric`   | `cost \| tokens`        | Which measure the time-series chart shows.      |
| `from`,`to`| ISO strings             | Range sent to the API.                          |
| `loading`  | boolean                 | Disables refresh while a request is in flight.  |
| `error`    | string \| null          | Error banner.                                   |
| `data`     | `UsageResponse \| null` | Last successful response.                       |

Behavior:

- `onMount` initializes the range to the last 30 days and loads once.
- Clicking a preset recomputes `from`/`to` from `new Date()` and immediately
  reloads.
- Changing `groupBy` triggers a reload (`onchange={load}`). Changing `metric`
  does **not** hit the network — both cost and token data are already in the
  response.
- The `custom` preset exists in the type but the UI has no date inputs yet;
  only the four quick presets are exposed. (Known follow-up: wire up custom
  date inputs.)

## Charts (`lib/Chart.svelte`)

A thin wrapper around ECharts:

- Uses `echarts/core` with explicit module registration (`LineChart`,
  `BarChart`, `GridComponent`, `TooltipComponent`, `LegendComponent`,
  `DataZoomComponent`, `CanvasRenderer`) to keep the bundle tree-shaken.
- Initializes on mount, disposes on destroy, resizes on `window.resize`.
- Re-applies the chart option via `$effect` whenever the `option` prop changes
  (`setOption(option, true)`).

### Time-series chart

Built in `buildTimeOption(data, metric, groupBy)`:

- **`groupBy` = `model`/`user`/`chat`**: one stacked area series per key from
  `series_keys`, values aggregated per `time` bucket from `timeseries`. Series
  are named by the matching row `label` (e.g. user name instead of user id).
- **`groupBy` = `day`**: a single area series built directly from `rows`
  (one point per day), since each row already is a time bucket.
- Y-axis and tooltip format according to `metric` (`formatAxisCost` /
  `formatTokens`).
- Interactive zoom via `dataZoom` (mouse-wheel `inside` + slider). Scrollable
  legend for many series.

### Top-cost bar chart

Built in `buildBarOption(data)`: the top 15 breakdown rows by cost, horizontal
bars, truncated labels, cost-formatted tooltips.

## Summary cards and table

- Cards: total cost, total tokens (with in/out hint), requests, active users,
  average cost per request.
- Table: breakdown rows sorted by cost, columns adapt to `groupBy` (cost,
  requests, tokens, and users for `model`/`day`). Empty state renders a
  "No usage in this range." row.

## Formatting (`lib/format.ts`)

| Function          | Behavior                                                        |
| ----------------- | --------------------------------------------------------------- |
| `formatCost`      | USD; 2–4 decimals, or 4–6 decimals for values < $1 when `precise`. |
| `formatTokens`    | Compact notation (`1.2M`).                                       |
| `formatInt`       | Grouped integer.                                                 |
| `formatAxisCost`  | Compact axis labels (`$1.2k`, `$0.042`).                         |

## API client (`lib/api.ts`)

- Exports the response types mirroring the Go structs and the `fetchUsage`
  function.
- `fetchUsage` builds `/api/usage` query params, throws `Error` with the
  backend's `error` field on non-2xx, and returns the parsed payload.
- Only `/api/usage` is called by the UI today (`/api/summary`, `/api/models`,
  `/api/meta` are available for future UI).

## Styling

`app.css` defines a dark theme via CSS custom properties (`--bg`, `--panel`,
`--accent`, …) and system fonts. Layout is responsive: cards use an
auto-fit grid, the two panels stack below 1000px. No CSS framework is used to
keep the bundle small.

## Build & embed

- `npm run build` (Vite) emits `web/dist/index.html` plus hashed assets.
- The Docker build runs this before `go build`, and
  `//go:embed all:web/dist` in `main.go` compiles the assets into the binary.
- In development, the `web` container runs `npm run dev` on `:5173` and proxies
  `/api` to `API_PROXY_TARGET` (default `http://localhost:8080`; the dev compose
  sets `http://api:8080`). `VITE_USE_POLLING` enables polling file watching
  for bind mounts. See [architecture.md](architecture.md#development-stack).
- Verification: `npm run check` (`svelte-check`) and `npm run build` both run in
  the image build; `make check` runs `svelte-check` in the dev container.
