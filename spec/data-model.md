# Data Model

The tracker reads **`chat_message`**, owned by Open WebUI, as the source of
truth for usage, plus `"user"` and `model` for display names. It also reads
`"group"` and `group_member` to authorize all-user cost access. No
tracker-specific tables or schemas are created.

## Group-based all-user access

The authenticated identity is first resolved to an Open WebUI `"user"` row.
That user is allowed to view all users' usage when a row in `group_member`
connects them to any `"group"` row whose `name` is exactly `cost`. The check
uses direct membership; parent/child group membership is not inherited. If
there is no matching membership, requests remain restricted to the mapped
user. Group data is only used for authorization and is never returned by the
API.

## `chat_message` (Open WebUI)

Defined in the Open WebUI source at `backend/open_webui/models/chat_messages.py`
and created by migration `8452d01d26d7_add_chat_message_table.py`.

| Column           | Type        | Relevance to the tracker                             |
| ---------------- | ----------- | ---------------------------------------------------- |
| `id`             | `text` PK   | Composite: `{chat_id}-{message_id}`. Not used.       |
| `chat_id`        | `text`      | FK to `chat.id`; distinct count for "chats".         |
| `user_id`        | `text`      | Grouping dimension; empty strings possible.          |
| `role`           | `text`      | **Filter:** only `assistant` rows carry usage/cost.  |
| `model_id`       | `text`      | Grouping dimension; null for some local models.      |
| `usage`          | `json`      | Token counts and cost. See below.                    |
| `created_at`     | `bigint`    | Epoch **seconds**, indexed. Range filter & buckets.  |
| `updated_at`     | `bigint`    | Epoch seconds. Not used.                             |
| `done`           | `boolean`   | Not used; a partial message may still have usage.    |
| `error`          | `json`      | Not used.                                            |

Relevant indexes: `chat_message_model_created_idx (model_id, created_at)`,
`chat_message_user_created_idx (user_id, created_at)`, plus `created_at` and
`chat_id` indexes. Aggregations are written to be able to use these.

Legacy Open WebUI stored history inside the `chat.chat` JSON blob. This version
backfills `chat_message` from it during the migration, so the tracker does not
read the blob. See
[decisions.md](decisions.md#d7-chat_message-instead-of-the-legacy-chat-json-blob).

## The `usage` JSON contract

Open WebUI's `normalize_usage()` (`backend/open_webui/utils/response.py`)
rewrites provider payloads (OpenAI, Ollama, llama.cpp) into a canonical shape
before storing. The canonical fields are:

| Field                  | Meaning                                        |
| ---------------------- | ---------------------------------------------- |
| `input_tokens`         | Prompt/input token count.                      |
| `output_tokens`        | Completion/output token count.                 |
| `total_tokens`         | Input + output.                                |
| `cost`                 | **USD**, as reported by the provider/proxy.    |
| `is_byok`              | Whether the request used bring-your-own-key.   |
| `cost_details`         | Provider-specific upstream cost breakdown.     |
| `prompt_tokens_details`, `output_tokens_details` | Cached/reasoning token breakdown. |

`normalize_usage()` **adds** the canonical keys to the original object; it does
not remove provider-native keys. A message can therefore contain aliases too:

| Canonical        | Provider aliases                       |
| ---------------- | -------------------------------------- |
| `input_tokens`   | `prompt_tokens`, `prompt_eval_count`   |
| `output_tokens`  | `completion_tokens`, `eval_count`, `predicted_n` |
| `total_tokens`   | (none)                                 |

### Extraction SQL

Defined once in `internal/store/store.go` (`usageCTE`) and shared by every
query:

```sql
CASE WHEN json_typeof(usage->'input_tokens') = 'number'
     THEN (usage->>'input_tokens')::bigint
     WHEN json_typeof(usage->'prompt_tokens') = 'number'
     THEN (usage->>'prompt_tokens')::bigint
     ELSE 0 END AS input_tokens
-- output_tokens: output_tokens -> completion_tokens -> 0
-- total_tokens:  total_tokens -> 0
-- cost:          cost -> 0
-- has_cost:      whether cost is a JSON number (for uncosted_requests)
```

The CTE takes `$1`/`$2` (range, epoch seconds) and `$3` (user id, `''` for
all users) from `store.Filter`, so the user filter applies to every
aggregation; query-specific parameters start at `$4`. The `Models` and `Users`
queries apply the same `$3` filter outside the CTE. Authorization decides
whether `$3` is the caller's id or whether a wider filter is allowed (D33/D34).

Design notes:

- `json_typeof(...) = 'number'` guards against non-numeric values (some
  providers store strings), which would otherwise break the cast.
- Everything is cast to `bigint`/`numeric` so `SUM` returns predictable types;
  `SUM` of `bigint` in Postgres yields `numeric`, so results are explicitly cast
  to `::bigint` and `::float8` at the outer level.
- `total_tokens` is resolved at aggregation time as
  `CASE WHEN total_tokens > 0 THEN total_tokens ELSE input_tokens + output_tokens END`
  (constant `totalExpr`).

### Cost semantics

- Cost is whatever the upstream recorded in `usage.cost`, assumed USD.
- If a message has no `cost`, it contributes `0` to cost but its tokens still
  count. The UI shows cost only; it does not fabricate prices. Totals report
  how many such messages there are (`uncosted_requests`) so the UI can say
  when the cost is incomplete.
- `is_byok` and `cost_details` are **not** used yet. They are candidates for
  future breakdowns (e.g. BYOK vs platform cost) — see
  [decisions.md](decisions.md#open-questions).

## Aggregation semantics

| Output          | Definition                                                                |
| --------------- | ------------------------------------------------------------------------- |
| `requests`      | `COUNT(*)` of qualifying assistant messages. One message ≈ one response.  |
| `input_tokens`  | `SUM(input_tokens)` across qualifying messages.                           |
| `output_tokens` | `SUM(output_tokens)`.                                                     |
| `total_tokens`  | `SUM(resolved total_tokens)` (see above).                                 |
| `cost`          | `SUM(cost)` in USD.                                                       |
| `uncosted_requests` | Totals only: `COUNT(*)` of messages without a numeric `cost`.         |
| `users`         | `COUNT(DISTINCT user_id)` within the group (or range, for totals).        |
| `chats`         | `COUNT(DISTINCT chat_id)` within the group (or range, for totals).        |

Grouping dimensions:

| `groupBy` | Key                       | Label                                            |
| --------- | ------------------------- | ------------------------------------------------ |
| `model`   | `COALESCE(model_id,'unknown')` | `model.name` → id (via LEFT JOIN)           |
| `user`    | `COALESCE(user_id,'unknown')`  | `"user".name` → `email` → id (via LEFT JOIN) |
| `day`     | `YYYY-MM-DD` in `tz`       | same as key                                      |

`model` holds Open WebUI's workspace/admin model entries. Messages can
reference models that were deleted or never had an entry, and `name` can be
empty; both fall back to the id. `meta` (JSON stored as text) is only read
per model by `/api/model-image`, for `profile_image_url`, since it may hold
large base64 images.

Day/hour buckets are computed in Postgres:

```sql
to_char(to_timestamp(created_at) AT TIME ZONE $tz, 'YYYY-MM-DD')            -- day
to_char(date_trunc('hour', to_timestamp(created_at) AT TIME ZONE $tz), ...) -- hour
```

`created_at` is epoch seconds (UTC); `AT TIME ZONE` shifts it into the
requested display timezone *before* bucketing.

Per-chat aggregation (`internal/store/chats.go`) extends the shared CTE with
one row per `chat_id` and immediately reduces it to statistics
(`percentile_cont`, window ranks for top-N% shares) and a histogram
(`width_bucket` over fixed 1-2-5 edges). Chat ids never leave the query.

## Mock database (development)

`dev/db/initdb/01-schema.sql` recreates `"user"`, `model`, `chat`, and
`chat_message` with the columns and indexes the tracker reads. It must track
upstream whenever the tracker starts reading a new column. It is idempotent,
so `make mock-sql` also adds new tables to an existing dev database.

`dev/db/initdb/02-mock.sql` adds a separate `mock` schema (never present in a
real Open WebUI database):

| Function | Purpose |
| -------- | ------- |
| `mock.add_message(model, user, input, output, cost, at, chat, usage)` | Insert one assistant message (and its user prompt); creates user/chat on demand. `usage` overrides the generated payload verbatim. |
| `mock.add_user(id, name, email)` | Insert a user if absent. |
| `mock.add_model(id, name, image)` | Create or update a `model` entry; `image` becomes `meta.profile_image_url`. |
| `mock.seed(days, users, per_day, seed)` | Append a deterministic history ending now, with weekday/office-hour shape. |
| `mock.reset()` | Truncate the Open WebUI tables. |

Seeded chats live within a day, have long-tailed lengths, and mostly stick to
one model (picked from a hash of the chat id), which yields realistic per-chat
distributions including zero-cost chats on local models. `02-mock.sql` is
idempotent; `make mock-sql` reapplies it (and `01-schema.sql`) to a running
database.

`mock.seed()` covers the edge cases the extraction SQL must handle: canonical
usage with cost, Ollama rows (canonical + native aliases, no cost), alias-only
rows, string-typed `cost`, `NULL` `model_id`, user-role rows without usage,
models with no `model` entry (deleted) or an empty name, and images the
tracker must refuse (remote URL, SVG). Prices, names and images live in
`mock.model` (USD per 1M tokens) and are illustrative only.

`dev/db/initdb/03-seed.sh` calls `mock.seed()` on first init unless
`MOCK_SEED=0`.

## Data volume considerations

- The table can hold millions of rows; all filtering/aggregation is pushed to
  Postgres and uses the existing indexes where possible.
- `/api/usage` returns **all** breakdown rows, un-paginated, which is fine
  for `model`/`user`/`day` cardinality.
- `/api/chat-distribution` returns at most ~30 buckets regardless of chat
  count; the per-chat rows exist only inside Postgres.
- Time-series cardinality is bounded by `MAX_SERIES` (top-N by cost plus an
  `other` bucket).
