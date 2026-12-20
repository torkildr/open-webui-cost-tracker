package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	// Guards against tracker bugs; a SELECT-only role is the real boundary.
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.MaxConns = 8
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

type GroupBy string

const (
	ByModel GroupBy = "model"
	ByUser  GroupBy = "user"
	ByDay   GroupBy = "day"
)

func ParseGroupBy(v string) (GroupBy, bool) {
	switch GroupBy(v) {
	case ByModel, ByUser, ByDay:
		return GroupBy(v), true
	default:
		return "", false
	}
}

type Interval string

const (
	IntervalDay  Interval = "day"
	IntervalHour Interval = "hour"
)

func ParseInterval(v string) (Interval, bool) {
	switch Interval(v) {
	case IntervalDay, IntervalHour:
		return Interval(v), true
	default:
		return "", false
	}
}

type Filter struct {
	From, To int64 // epoch seconds, inclusive
	// Empty means all users.
	UserID string
}

// args are $1-$3 of usageCTE, then extra.
func (f Filter) args(extra ...any) []any {
	return append([]any{f.From, f.To, f.UserID}, extra...)
}

type Totals struct {
	Cost         float64 `json:"cost"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	TotalTokens  int64   `json:"total_tokens"`
	Requests     int64   `json:"requests"`
	Users        int64   `json:"users"`
	Chats        int64   `json:"chats"`
	// Requests without a numeric cost; counted as $0.
	UncostedRequests int64 `json:"uncosted_requests"`
}

type GroupRow struct {
	Key          string  `json:"key"`
	Label        string  `json:"label"`
	Cost         float64 `json:"cost"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	TotalTokens  int64   `json:"total_tokens"`
	Requests     int64   `json:"requests"`
	Users        int64   `json:"users"`
	Chats        int64   `json:"chats"`
}

type SeriesPoint struct {
	Time         string  `json:"time"`
	Key          string  `json:"key"`
	Cost         float64 `json:"cost"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	TotalTokens  int64   `json:"total_tokens"`
	Requests     int64   `json:"requests"`
}

// usageCTE is the single extraction point for chat_message.usage. Provider-native
// aliases are a fallback; normalize_usage() writes the canonical keys.
const usageCTE = `
WITH u AS (
	SELECT
		created_at,
		user_id,
		chat_id,
		model_id,
		CASE WHEN json_typeof(usage->'input_tokens') = 'number'
			THEN (usage->>'input_tokens')::bigint
			WHEN json_typeof(usage->'prompt_tokens') = 'number'
			THEN (usage->>'prompt_tokens')::bigint
			ELSE 0 END AS input_tokens,
		CASE WHEN json_typeof(usage->'output_tokens') = 'number'
			THEN (usage->>'output_tokens')::bigint
			WHEN json_typeof(usage->'completion_tokens') = 'number'
			THEN (usage->>'completion_tokens')::bigint
			ELSE 0 END AS output_tokens,
		CASE WHEN json_typeof(usage->'total_tokens') = 'number'
			THEN (usage->>'total_tokens')::bigint
			ELSE 0 END AS total_tokens,
		CASE WHEN json_typeof(usage->'cost') = 'number'
			THEN (usage->>'cost')::numeric
			ELSE 0 END AS cost,
		json_typeof(usage->'cost') IS NOT DISTINCT FROM 'number' AS has_cost
	FROM chat_message
	WHERE role = 'assistant'
		AND usage IS NOT NULL
		AND created_at >= $1
		AND created_at <= $2
		AND ($3::text = '' OR user_id = $3)
)
`

const totalExpr = `CASE WHEN total_tokens > 0 THEN total_tokens ELSE input_tokens + output_tokens END`

func (s *Store) Summary(ctx context.Context, f Filter) (Totals, error) {
	q := usageCTE + `
SELECT
	COALESCE(SUM(cost), 0)::float8,
	COALESCE(SUM(input_tokens), 0)::bigint,
	COALESCE(SUM(output_tokens), 0)::bigint,
	COALESCE(SUM(` + totalExpr + `), 0)::bigint,
	COUNT(*)::bigint,
	COUNT(DISTINCT user_id)::bigint,
	COUNT(DISTINCT chat_id)::bigint,
	COUNT(*) FILTER (WHERE NOT has_cost)::bigint
FROM u`

	var t Totals
	err := s.pool.QueryRow(ctx, q, f.args()...).Scan(
		&t.Cost, &t.InputTokens, &t.OutputTokens, &t.TotalTokens,
		&t.Requests, &t.Users, &t.Chats, &t.UncostedRequests,
	)
	return t, err
}

func (s *Store) Breakdown(ctx context.Context, groupBy GroupBy, f Filter, tz string) ([]GroupRow, error) {
	var keyExpr, labelExpr, join string
	args := f.args()

	switch groupBy {
	case ByModel:
		// Deleted or unnamed models fall back to the id.
		keyExpr = `COALESCE(u.model_id, 'unknown')`
		labelExpr = `COALESCE(NULLIF(m.name, ''), u.model_id, 'unknown')`
		join = `LEFT JOIN model m ON m.id = u.model_id`
	case ByUser:
		keyExpr = `COALESCE(u.user_id, 'unknown')`
		labelExpr = userLabel(`u.user_id, 'unknown'`)
		join = `LEFT JOIN "user" usr ON usr.id = u.user_id`
	case ByDay:
		keyExpr = `to_char(to_timestamp(created_at) AT TIME ZONE $4, 'YYYY-MM-DD')`
		labelExpr = keyExpr
		args = append(args, tz)
	}

	q := usageCTE + fmt.Sprintf(`
SELECT
	%s AS key,
	%s AS label,
	COALESCE(SUM(u.cost), 0)::float8,
	COALESCE(SUM(u.input_tokens), 0)::bigint,
	COALESCE(SUM(u.output_tokens), 0)::bigint,
	COALESCE(SUM(%s), 0)::bigint,
	COUNT(*)::bigint,
	COUNT(DISTINCT u.user_id)::bigint,
	COUNT(DISTINCT u.chat_id)::bigint
FROM u
%s
GROUP BY 1, 2
ORDER BY 3 DESC, 1 ASC`, keyExpr, labelExpr, qualifyTotal(totalExpr), join)

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]GroupRow, 0)
	for rows.Next() {
		var r GroupRow
		if err := rows.Scan(
			&r.Key, &r.Label, &r.Cost, &r.InputTokens, &r.OutputTokens,
			&r.TotalTokens, &r.Requests, &r.Users, &r.Chats,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Timeseries(ctx context.Context, groupBy GroupBy, interval Interval, f Filter, tz string) ([]SeriesPoint, error) {
	keyExpr := `COALESCE(model_id, 'unknown')`
	if groupBy == ByUser {
		keyExpr = `COALESCE(user_id, 'unknown')`
	} else if groupBy == ByDay {
		keyExpr = `to_char(to_timestamp(created_at) AT TIME ZONE $4, 'YYYY-MM-DD')`
	}

	timeExpr := `to_char(to_timestamp(created_at) AT TIME ZONE $4, 'YYYY-MM-DD')`
	if interval == IntervalHour {
		timeExpr = `to_char(date_trunc('hour', to_timestamp(created_at) AT TIME ZONE $4), 'YYYY-MM-DD"T"HH24:00')`
	}

	q := usageCTE + fmt.Sprintf(`
SELECT
	%s AS bucket,
	%s AS key,
	COALESCE(SUM(cost), 0)::float8,
	COALESCE(SUM(input_tokens), 0)::bigint,
	COALESCE(SUM(output_tokens), 0)::bigint,
	COALESCE(SUM(%s), 0)::bigint,
	COUNT(*)::bigint
FROM u
GROUP BY 1, 2
ORDER BY 1 ASC`, timeExpr, keyExpr, totalExpr)

	rows, err := s.pool.Query(ctx, q, f.args(tz)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SeriesPoint, 0)
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(
			&p.Time, &p.Key, &p.Cost, &p.InputTokens, &p.OutputTokens,
			&p.TotalTokens, &p.Requests,
		); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Models(ctx context.Context, f Filter) ([]string, error) {
	const q = `
SELECT DISTINCT model_id
FROM chat_message
WHERE role = 'assistant'
	AND model_id IS NOT NULL
	AND created_at >= $1
	AND created_at <= $2
	AND ($3::text = '' OR user_id = $3)
ORDER BY model_id`
	rows, err := s.pool.Query(ctx, q, f.args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type UserRef struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// userLabel expects "user" aliased usr; idExpr covers deleted users.
func userLabel(idExpr string) string {
	return `COALESCE(NULLIF(usr.name, ''), usr.email, ` + idExpr + `)`
}

func (s *Store) Users(ctx context.Context, f Filter) ([]UserRef, error) {
	q := `
SELECT DISTINCT cm.user_id, ` + userLabel("cm.user_id") + ` AS label
FROM chat_message cm
LEFT JOIN "user" usr ON usr.id = cm.user_id
WHERE cm.role = 'assistant'
	AND cm.usage IS NOT NULL
	AND cm.user_id IS NOT NULL
	AND cm.created_at >= $1
	AND cm.created_at <= $2
	AND ($3::text = '' OR cm.user_id = $3)
ORDER BY 2, 1`
	rows, err := s.pool.Query(ctx, q, f.args()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]UserRef, 0)
	for rows.Next() {
		var u UserRef
		if err := rows.Scan(&u.ID, &u.Label); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UserByIdentity matches id or case-insensitive email, preferring id; nil if none.
func (s *Store) UserByIdentity(ctx context.Context, identity string) (*UserRef, error) {
	q := `
SELECT usr.id, ` + userLabel("usr.id") + `
FROM "user" usr
WHERE usr.id = $1 OR lower(usr.email) = lower($1)
ORDER BY usr.id = $1 DESC, usr.id
LIMIT 1`
	var u UserRef
	err := s.pool.QueryRow(ctx, q, identity).Scan(&u.ID, &u.Label)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// CanViewAllUsers reports whether userID belongs to a group named exactly "cost".
func (s *Store) CanViewAllUsers(ctx context.Context, userID string) (bool, error) {
	const q = `
SELECT EXISTS (
	SELECT 1
	FROM "group" g
	JOIN group_member gm ON gm.group_id = g.id
	WHERE g.name = 'cost' AND gm.user_id = $1
)`
	var allowed bool
	err := s.pool.QueryRow(ctx, q, userID).Scan(&allowed)
	return allowed, err
}

func qualifyTotal(expr string) string {
	r := strings.NewReplacer(
		"total_tokens", "u.total_tokens",
		"input_tokens", "u.input_tokens",
		"output_tokens", "u.output_tokens",
	)
	return r.Replace(expr)
}
