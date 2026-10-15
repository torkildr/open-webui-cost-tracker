# Open WebUI integration

The tracker can add a **"Cost" entry to Open WebUI's sidebar** so users can jump
from the chat UI to the dashboard. This is the only place the tracker touches
serving Open WebUI: it is a reverse-proxy override plus a small script, and it
does not modify Open WebUI itself, its database, or its containers.

## Mechanism

Open WebUI's `app.html` loads `/static/loader.js` on every page and the file is
**shipped empty on purpose** as a customization hook:

- `open-webui/src/app.html` contains
  `<script src="/static/loader.js" defer crossorigin="use-credentials">`.
- `open-webui/backend/open_webui/config.py` copies the (empty) file from
  `static/static/loader.js` into the served static directory at startup.

The reverse proxy replaces that one path with a script served by the tracker:

```
GET /static/loader.js   ──(rewrite)──▶   {BASE_PATH}/owui/link.js   ──▶  tracker
```

The script is an ordinary static asset: it lives at `web/public/owui/link.js`,
Vite copies it into the embedded frontend, and the tracker's static handler
serves it at `{BASE_PATH}/owui/link.js`. The only special treatment is the
`__BASE_PATH__` token it contains, which the shared asset renderer
(`internal/api/assets.go`) substitutes at startup so the link points at the
right prefix regardless of `BASE_PATH`. No per-asset handler or route is needed
— adding another integration asset is just adding a file under `public/`.

`{BASE_PATH}/owui/*` is served **without** `AUTH_HEADER`: it is inert static
JavaScript with no data, so a subresource should not depend on the SSO proxy
forwarding headers. Everything else the tracker serves still requires the
header; see the proxy notes below.

See [`spec/api.md`](api.md#static-frontend) for how rendering works, and
[frontend.md](frontend.md#layout) for where the file lives.

## The script

`web/public/owui/link.js` runs inside the Open WebUI SPA. Open WebUI (Svelte)
renders the sidebar client-side and rebuilds it on navigation, so the script:

- inserts a full-width **"Cost"** entry after the pinned menu items
  (`#pinned-menu-items-list`), styled with Open WebUI's own Tailwind classes so
  it matches "New Chat" / "Search" / "Notes";
- also inserts an icon-only variant into the collapsed sidebar rail, which nests
  its navbar inside the sidebar-toggle `<button>` (so the entry is a sibling of
  that button, not a child);
- watches the DOM with a `MutationObserver` and re-inserts the entry if
  Open WebUI removes it;
- marks the link `rel="external"` so SvelteKit's client router does **not**
  intercept the click — the browser performs a real navigation to the tracker.

The script contains no data access and no configuration beyond the base path.

## Reverse proxy (Caddy example)

```
ai.example.com {
    # Tracker itself (API + dashboard).
    @cost path /cost /cost/* /outpost.goauthentik.io/*
    handle @cost {
        import auth with_headers
        reverse_proxy open-webui-cost-tracker:8080
    }

    # Open WebUI's empty customization hook: serve the tracker's sidebar script.
    # Public: it is inert static JS, so it is served without auth (the tracker
    # exempts {BASE_PATH}/owui/*). A subresource should not depend on the SSO
    # proxy forwarding headers.
    handle /static/loader.js {
        rewrite * /cost/owui/link.js
        reverse_proxy open-webui-cost-tracker:8080
    }

    handle {
        reverse_proxy open-webui:8080
    }
}
```

Notes:

- The rewrite target is `{BASE_PATH}/owui/link.js` (`/cost/owui/link.js` above).
- The tracker serves `{BASE_PATH}/owui/*` **without** `AUTH_HEADER` (see
  `authExempt` in `internal/api/middleware.go`), so run **no** `forward_auth`
  for `/static/loader.js`. The asset is inert static JS and reveals nothing; the
  same reasoning as Open WebUI serving its own shell to unauthenticated users.
  Everything else the tracker serves still requires the header.
- The `handle` blocks are mutually exclusive; the bare `handle` must stay last.

## Upstream coupling

The integration depends on Open WebUI internals. If Open WebUI changes the
sidebar, update `web/public/owui/link.js`:

| Selector / hook            | Used for                                         |
| -------------------------- | ------------------------------------------------ |
| `/static/loader.js`        | The empty customization hook the proxy overrides. |
| `#sidebar`                 | The visible sidebar (expanded nav or rail).      |
| `#pinned-menu-items-list`  | Anchor for the expanded entry.                   |
| `:scope > button` (rail)   | The collapsed rail's toggle button.              |

Verified against Open WebUI **v0.12.2** (`open-webui/src/app.html`,
`src/lib/components/layout/Sidebar.svelte`). See
[decisions.md](decisions.md#d27-sidebar-link-injected-via-open-webui-loaderjs).
