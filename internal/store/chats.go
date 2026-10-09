package store

import (
	"context"
	"fmt"
	"math"
	"strconv"
)

// Per-chat aggregates are only ever returned as a distribution: chat ids never
// leave the database (see spec/decisions.md, D18).

// ChatMetric is the per-chat value a distribution is computed over.
type ChatMetric string

const (
	ChatMetricCost   ChatMetric = "cost"
	ChatMetricTokens ChatMetric = "tokens"
)

func ParseChatMetric(v string) (ChatMetric, bool) {
	switch ChatMetric(v) {
	case ChatMetricCost, ChatMetricTokens:
		return ChatMetric(v), true
	default:
		return "", false
	}
}

// Bucket edges follow a 1-2-5 log scale; chat costs and sizes are heavily
// long-tailed, so linear bins would put almost everything in the first one.
var (
	costEdges  = edges125(-4, 3) // $0.0001 … $1000
	tokenEdges = edges125(1, 7)  // 10 … 10M tokens
)

func edges125(fromExp, toExp int) []float64 {
	var out []float64
	for e := fromExp; e < toExp; e++ {
		for _, m := range []int{1, 2, 5} {
			v, _ := strconv.ParseFloat(fmt.Sprintf("%de%d", m, e), 64)
			out = append(out, v)
		}
	}
	return append(out, math.Pow10(toExp))
}

type ChatStats struct {
	Count  int64   `json:"count"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	P90    float64 `json:"p90"`
	P99    float64 `json:"p99"`
	Max    float64 `json:"max"`
	// Share of the metric's total held by the top 1% / 10% of chats.
	Top1Share  float64 `json:"top_1pct_share"`
	Top10Share float64 `json:"top_10pct_share"`
}

// ChatBucket covers chats whose metric value v satisfies Min <= v < Max.
// Max is nil for the open-ended last bucket. A bucket with Min == Max == 0
// holds chats with no cost (or no tokens).
type ChatBucket struct {
	Min          float64  `json:"min"`
	Max          *float64 `json:"max"`
	Chats        int64    `json:"chats"`
	Requests     int64    `json:"requests"`
	Cost         float64  `json:"cost"`
	InputTokens  int64    `json:"input_tokens"`
	OutputTokens int64    `json:"output_tokens"`
	TotalTokens  int64    `json:"total_tokens"`
}

// chatCTE extends usageCTE with one row per chat (within the range).
const chatCTE = usageCTE + `,
c AS (
	SELECT
		SUM(cost)::float8 AS cost,
		SUM(input_tokens)::bigint AS input_tokens,
		SUM(output_tokens)::bigint AS output_tokens,
		SUM(` + totalExpr + `)::bigint AS total_tokens,
		COUNT(*)::bigint AS requests
	FROM u
	GROUP BY chat_id
)
`

func chatValueExpr(m ChatMetric) string {
	if m == ChatMetricTokens {
		return `total_tokens::float8`
	}
	return `cost`
}

func (s *Store) ChatStats(ctx context.Context, metric ChatMetric, from, to int64) (ChatStats, error) {
	q := chatCTE + `,
r AS (
	SELECT v, row_number() OVER (ORDER BY v DESC) AS rn, COUNT(*) OVER () AS n
	FROM (SELECT ` + chatValueExpr(metric) + ` AS v FROM c) x
)
SELECT
	COUNT(*)::bigint,
	COALESCE(AVG(v), 0)::float8,
	COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY v), 0)::float8,
	COALESCE(percentile_cont(0.9) WITHIN GROUP (ORDER BY v), 0)::float8,
	COALESCE(percentile_cont(0.99) WITHIN GROUP (ORDER BY v), 0)::float8,
	COALESCE(MAX(v), 0)::float8,
	COALESCE(SUM(v) FILTER (WHERE rn <= CEIL(n * 0.01)) / NULLIF(SUM(v), 0), 0)::float8,
	COALESCE(SUM(v) FILTER (WHERE rn <= CEIL(n * 0.10)) / NULLIF(SUM(v), 0), 0)::float8
FROM r`

	var st ChatStats
	err := s.pool.QueryRow(ctx, q, from, to).Scan(
		&st.Count, &st.Mean, &st.Median, &st.P90, &st.P99, &st.Max, &st.Top1Share, &st.Top10Share,
	)
	return st, err
}

// ChatBuckets returns the histogram of chats over the metric. Interior empty
// buckets are included so the histogram has no gaps; leading and trailing
// empty buckets are trimmed.
func (s *Store) ChatBuckets(ctx context.Context, metric ChatMetric, from, to int64) ([]ChatBucket, error) {
	edges := costEdges
	if metric == ChatMetricTokens {
		edges = tokenEdges
	}

	// width_bucket: 0 below edges[0], i for edges[i-1] <= v < edges[i],
	// len(edges) at or above the last edge. -1 marks zero-valued chats.
	q := chatCTE + `
SELECT
	b,
	COUNT(*)::bigint,
	COALESCE(SUM(requests), 0)::bigint,
	COALESCE(SUM(cost), 0)::float8,
	COALESCE(SUM(input_tokens), 0)::bigint,
	COALESCE(SUM(output_tokens), 0)::bigint,
	COALESCE(SUM(total_tokens), 0)::bigint
FROM (
	SELECT c.*, CASE WHEN v <= 0 THEN -1 ELSE width_bucket(v, $3::float8[]) END AS b
	FROM (SELECT c.*, ` + chatValueExpr(metric) + ` AS v FROM c) c
) x
GROUP BY b
ORDER BY b`

	rows, err := s.pool.Query(ctx, q, from, to, edges)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byIndex := map[int]ChatBucket{}
	for rows.Next() {
		var b int
		var cb ChatBucket
		if err := rows.Scan(&b, &cb.Chats, &cb.Requests, &cb.Cost,
			&cb.InputTokens, &cb.OutputTokens, &cb.TotalTokens); err != nil {
			return nil, err
		}
		byIndex[b] = cb
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]ChatBucket, 0, len(byIndex))
	if zero, ok := byIndex[-1]; ok {
		zeroMax := 0.0
		zero.Max = &zeroMax
		out = append(out, zero)
	}
	lo, hi := len(edges)+1, -1
	for b := range byIndex {
		if b >= 0 {
			lo, hi = min(lo, b), max(hi, b)
		}
	}
	for b := lo; b <= hi; b++ {
		cb := byIndex[b]
		if b > 0 {
			cb.Min = edges[b-1]
		}
		if b < len(edges) {
			upper := edges[b]
			cb.Max = &upper
		}
		out = append(out, cb)
	}
	return out, nil
}
