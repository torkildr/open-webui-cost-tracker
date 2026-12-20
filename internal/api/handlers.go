package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"owui-cost-tracker/internal/store"
)

const dateLayout = "2006-01-02"

type rangeInfo struct {
	From     time.Time
	To       time.Time
	Timezone string
	User     string
}

func (rng rangeInfo) filter() store.Filter {
	return store.Filter{From: rng.From.Unix(), To: rng.To.Unix(), UserID: rng.User}
}

// parseTimeParam accepts unix, RFC3339 or YYYY-MM-DD; endOfDay applies to dates only.
func parseTimeParam(v string, fallback time.Time, endOfDay bool) (time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback, nil
	}

	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		return time.Unix(n, 0).UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	if t, err := time.Parse(dateLayout, v); err == nil {
		if endOfDay {
			return t.Add(24*time.Hour - time.Second), nil
		}
		return t, nil
	}
	return time.Time{}, errInvalid("invalid time value: " + v)
}

type errInvalid string

func (e errInvalid) Error() string { return string(e) }

// errForbidden maps to 403: the caller may not view the requested scope.
type errForbidden string

func (e errForbidden) Error() string { return string(e) }

func (s *Server) parseRange(r *http.Request) (rangeInfo, error) {
	q := r.URL.Query()
	now := time.Now().UTC()

	from, err := parseTimeParam(q.Get("from"), now.AddDate(0, 0, -30), false)
	if err != nil {
		return rangeInfo{}, err
	}
	to, err := parseTimeParam(q.Get("to"), now, true)
	if err != nil {
		return rangeInfo{}, err
	}
	if to.Before(from) {
		return rangeInfo{}, errInvalid("`to` must be after `from`")
	}

	tz := q.Get("tz")
	if tz == "" {
		tz = s.cfg.DefaultTimezone
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return rangeInfo{}, errInvalid("invalid tz: " + tz)
	}

	// Non-members of the "cost" group always see only their own user.
	user := strings.TrimSpace(q.Get("user"))
	if sc := scopeFrom(r); sc.userID != "" {
		if user != "" && user != sc.userID {
			return rangeInfo{}, errForbidden("viewing other users' usage is not permitted")
		}
		user = sc.userID
	}

	return rangeInfo{From: from, To: to, Timezone: tz, User: user}, nil
}

// writeRangeError maps parseRange errors to their status: 403 for forbidden
// scopes, 400 for the rest.
func writeRangeError(w http.ResponseWriter, err error) {
	var forbidden errForbidden
	if errors.As(err, &forbidden) {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	// Fail fast instead of waiting out QUERY_TIMEOUT.
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"default_timezone": s.cfg.DefaultTimezone,
		"max_series":       s.cfg.MaxSeries,
		"group_by":         []string{"model", "user", "day"},
		"chat_metrics":     []string{"cost", "tokens"},
		"intervals":        []string{"day", "hour"},
	})
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	rng, err := s.parseRange(r)
	if err != nil {
		writeRangeError(w, err)
		return
	}
	models, err := s.store.Models(r.Context(), rng.filter())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	rng, err := s.parseRange(r)
	if err != nil {
		writeRangeError(w, err)
		return
	}
	users, err := s.store.Users(r.Context(), rng.filter())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

// identity and user are null when absent or unmatched. `scope` tells clients
// whether the server restricts data to the caller's own user ("self") or not
// ("all"; no identity or member of the "cost" group).
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	identity := strings.TrimSpace(s.user(r))
	if identity == "" {
		writeJSON(w, http.StatusOK, map[string]any{"identity": nil, "user": nil, "scope": "all"})
		return
	}
	u, err := s.store.UserByIdentity(r.Context(), identity)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if u == nil {
		writeJSON(w, http.StatusOK, map[string]any{"identity": identity, "user": nil, "scope": "self"})
		return
	}
	canViewAll, err := s.store.CanViewAllUsers(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	scope := "self"
	if canViewAll {
		scope = "all"
	}
	writeJSON(w, http.StatusOK, map[string]any{"identity": identity, "user": u, "scope": scope})
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	rng, err := s.parseRange(r)
	if err != nil {
		writeRangeError(w, err)
		return
	}
	totals, err := s.store.Summary(r.Context(), rng.filter())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"range":  rangeResponse(rng),
		"totals": totals,
	})
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	rng, err := s.parseRange(r)
	if err != nil {
		writeRangeError(w, err)
		return
	}

	groupBy, ok := store.ParseGroupBy(r.URL.Query().Get("groupBy"))
	if !ok {
		groupBy = store.ByModel
	}

	interval := store.Interval(r.URL.Query().Get("interval"))
	if interval == "" {
		if rng.To.Sub(rng.From) <= 72*time.Hour {
			interval = store.IntervalHour
		} else {
			interval = store.IntervalDay
		}
	} else if _, ok := store.ParseInterval(string(interval)); !ok {
		writeError(w, http.StatusBadRequest, "invalid interval")
		return
	}

	f := rng.filter()
	rows, err := s.store.Breakdown(r.Context(), groupBy, f, rng.Timezone)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	totals, err := s.store.Summary(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	points, err := s.store.Timeseries(r.Context(), groupBy, interval, f, rng.Timezone)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	maxSeries := s.cfg.MaxSeries
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 50 {
			maxSeries = n
		}
	}
	points, keys := limitSeries(points, maxSeries)

	writeJSON(w, http.StatusOK, map[string]any{
		"range":       rangeResponse(rng, "interval", string(interval), "groupBy", string(groupBy)),
		"totals":      totals,
		"rows":        rows,
		"timeseries":  points,
		"series_keys": keys,
	})
}

func (s *Server) handleChatDistribution(w http.ResponseWriter, r *http.Request) {
	rng, err := s.parseRange(r)
	if err != nil {
		writeRangeError(w, err)
		return
	}
	metric := store.ChatMetricCost
	if v := r.URL.Query().Get("metric"); v != "" {
		if metric, err = parseChatMetric(v); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	f := rng.filter()
	totals, err := s.store.Summary(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	stats, err := s.store.ChatStats(r.Context(), metric, f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	buckets, err := s.store.ChatBuckets(r.Context(), metric, f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"range":   rangeResponse(rng, "metric", string(metric)),
		"totals":  totals,
		"stats":   stats,
		"buckets": buckets,
	})
}

func parseChatMetric(v string) (store.ChatMetric, error) {
	m, ok := store.ParseChatMetric(v)
	if !ok {
		return "", errInvalid("invalid metric")
	}
	return m, nil
}

func rangeResponse(rng rangeInfo, extra ...string) map[string]any {
	m := map[string]any{
		"from":      rng.From.UTC().Format(time.RFC3339),
		"to":        rng.To.UTC().Format(time.RFC3339),
		"from_unix": rng.From.Unix(),
		"to_unix":   rng.To.Unix(),
		"timezone":  rng.Timezone,
	}
	if rng.User != "" {
		m["user"] = rng.User
	}
	for i := 0; i+1 < len(extra); i += 2 {
		m[extra[i]] = extra[i+1]
	}
	return m
}

// limitSeries keeps the n highest-cost series and folds the rest into "other".
func limitSeries(points []store.SeriesPoint, n int) ([]store.SeriesPoint, []string) {
	if len(points) == 0 {
		return points, []string{}
	}

	costByKey := map[string]float64{}
	for _, p := range points {
		costByKey[p.Key] += p.Cost
	}

	keys := make([]string, 0, len(costByKey))
	for k := range costByKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if costByKey[keys[i]] == costByKey[keys[j]] {
			return keys[i] < keys[j]
		}
		return costByKey[keys[i]] > costByKey[keys[j]]
	})

	keep := map[string]bool{}
	if n > len(keys) {
		n = len(keys)
	}
	kept := keys[:n]
	for _, k := range kept {
		keep[k] = true
	}

	merged := map[string]*store.SeriesPoint{}
	for _, p := range points {
		key := p.Key
		if !keep[key] {
			key = "other"
		}
		id := p.Time + "\x00" + key
		m, ok := merged[id]
		if !ok {
			cp := p
			cp.Key = key
			merged[id] = &cp
			continue
		}
		m.Cost += p.Cost
		m.InputTokens += p.InputTokens
		m.OutputTokens += p.OutputTokens
		m.TotalTokens += p.TotalTokens
		m.Requests += p.Requests
	}

	out := make([]store.SeriesPoint, 0, len(merged))
	for _, p := range merged {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Time == out[j].Time {
			return out[i].Key < out[j].Key
		}
		return out[i].Time < out[j].Time
	})

	if len(kept) < len(keys) {
		kept = append(kept, "other")
	}
	return out, kept
}
