# Design Docs

This directory is the source of truth for **what** the Open WebUI Cost Tracker
does and **why** it is built the way it is. If code and docs disagree, that is a
bug: update whichever is wrong as part of the change.

| Document                     | Covers                                                          |
| ---------------------------- | --------------------------------------------------------------- |
| [architecture.md](architecture.md) | Components, request flow, deployment topology, build pipeline. |
| [data-model.md](data-model.md)     | The Open WebUI tables we read and the `usage` JSON contract.   |
| [api.md](api.md)                   | HTTP endpoints, parameters, response schemas, errors.          |
| [frontend.md](frontend.md)         | Dashboard structure, charting, state management.               |
| [configuration.md](configuration.md) | Environment variables and the auth model.                    |
| [integration.md](integration.md)   | Adding the tracker link to Open WebUI's sidebar.              |
| [decisions.md](decisions.md)       | Decision log: choices, rationale, consequences, open items.    |

## One-paragraph summary

The Cost Tracker is a small, **read-only** HTTP service that answers "how much
are we spending, on which models, by which users, over time?" for an Open WebUI
deployment. It connects to the *same Postgres database Open WebUI uses* and
aggregates the `usage` JSON attached to assistant messages in the
`chat_message` table. Cost is read directly from `usage.cost` (USD) when the
inference provider/proxy records it; token counts are always aggregated.
Results are served as JSON from `/api/*` and rendered by a single-page Svelte +
Apache ECharts dashboard that is compiled to static assets and embedded into
the Go binary.

## Scope

In scope:

- Aggregating assistant-message token usage and cost from Open WebUI Postgres.
- Grouping by model, user, or day, with a time series suitable for charts.
- The distribution of cost and tokens across chats, without exposing
  individual chats.
- Range filtering with timezone-aware day/hour buckets.
- A single-page dashboard with filters, charts, and a breakdown table.

Out of scope (for the current MVP):

- Writing anything to the Open WebUI database.
- Computing prices from a price catalog (see
  [decisions.md](decisions.md#d2-cost-is-read-from-usagecost-not-computed)).
- User management, alerting, budgets, exports.
- SQLite-backed Open WebUI instances (Postgres only).
- Owning authentication (delegated to an upstream auth proxy).
