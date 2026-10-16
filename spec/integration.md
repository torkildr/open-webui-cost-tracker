# Open WebUI integration

The tracker can add a **"Cost" entry to Open WebUI's sidebar** that shows the
dashboard inside Open WebUI, in place of the chat area, with Open WebUI's
sidebar still usable as the way back. This is the only place the tracker touches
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

`{BASE_PATH}/owui/{file}` is served **without** `AUTH_HEADER`: it is inert static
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
  that button, not a child). The toggle button fills the rail's height, so the
  icon sits at the bottom, just above the user menu, not with the nav icons;
- watches the DOM with a `MutationObserver` and re-inserts the entry if
  Open WebUI removes it;
- on a plain click, shows the dashboard **inline** (see below);
- marks the link `rel="external"` so SvelteKit's client router does **not**
  intercept clicks that fall through to the link — the browser then performs
  a real navigation to the tracker.

The script contains no data access and no configuration beyond the base path.

### Inline dashboard

A plain left click opens `{BASE_PATH}/` in an `<iframe>` appended to `<body>`
(outside the DOM Svelte manages), `position: fixed` over the content area:

- Its left edge follows `#sidebar`'s right edge (expanded, collapsed rail,
  resized or animating; tracked with a `ResizeObserver` and on DOM changes and
  window resizes), so the sidebar stays visible and clickable. In the expanded
  sidebar it starts after the right edge of `#sidebar-resizer`'s hit area
  instead: that handle overhangs the sidebar by a few pixels and is only
  grabbable on the overhang, so covering it would block resizing. Open WebUI
  captures the pointer while dragging, so dragging over the iframe works.
- `z-index: 30`: above page content, below Open WebUI's modals, toasts and
  mobile sidebar (`z-40`/`z-50`), so search and settings still work on top.
- The entry is highlighted (`aria-current="page"`) while it is open.
- It closes when Open WebUI navigates (the URL changes) or when another
  `#sidebar` link is followed (covers "New Chat" while already on `/`). It is
  removed, not hidden; reopening resumes the last-used route from
  `localStorage` (same origin).
- History: opening it pushes one entry onto Open WebUI's history, with the
  same URL. The entry copies SvelteKit's state (its history index) and adds
  `costTrackerInline: true`, so SvelteKit treats it as the page underneath.
  Back closes the dashboard and leaves you on that page, Forward reopens it,
  and a reload on that entry reopens it too. SvelteKit drops the marker when
  it replaces the state on startup, so the script sets it again while the
  dashboard is shown. Inside the dashboard, URL changes only replace (D30),
  so they add no entries.
- "New Chat" while already on `/` closes it, and SvelteKit replaces the
  entry in place, so the next Back lands on an identical `/` entry.
- Not inline: modified clicks (new tab/window) and narrow screens
  (`max-width: 767px`, Open WebUI's mobile breakpoint, where the sidebar
  overlays the content) navigate to the tracker as a page. The tracker then
  shows a back chevron next to its title, linking to the same-origin
  `document.referrer` (see [frontend.md](frontend.md#layout)).

The iframe is same-origin. The tracker itself sends
`Content-Security-Policy: frame-ancestors 'self'`, and a proxy sending
`X-Frame-Options: SAMEORIGIN` is fine too;
`DENY`/`'none'` breaks the inline view (the link still works with a modified
click).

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
- The tracker serves the files directly under `{BASE_PATH}/owui/` **without**
  `AUTH_HEADER`, and nothing else there (see
  [api.md](api.md#public-routes)), so run **no** `forward_auth`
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
| `#sidebar-resizer > *`     | Resize handle hit area; the inline view starts right of it. |
| `#sidebar a[href]`         | Other sidebar links, which close the inline view. |
| SvelteKit `history.state`  | Copied into the entry pushed on open; SvelteKit's popstate handler must keep treating an entry with its own index as "no navigation". |
| `z-40`/`z-50` overlays     | Modals and mobile sidebar must stay above the inline view (`z-index: 30`). |

Verified against a running Open WebUI **v0.12.2**
(`ghcr.io/open-webui/open-webui:v0.12.2` on Postgres, behind the Caddy config
above): entry in the expanded sidebar and the rail; inline view follows
collapse, expand and resize; New Chat, chat links, Back and the new-chat
shortcut close it; search, settings, user menu and release-notes modals show
above it; at 375px the entry navigates and the back chevron returns. See
[decisions.md](decisions.md#d27-sidebar-link-injected-via-open-webui-loaderjs)
and [D29](decisions.md#d29-dashboard-shown-inline-in-open-webui).
