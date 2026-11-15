package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"owui-cost-tracker/internal/config"
	"owui-cost-tracker/internal/store"
)

func TestParseTimeParam(t *testing.T) {
	fallback := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name     string
		in       string
		endOfDay bool
		want     time.Time
		wantErr  bool
	}{
		{name: "empty uses fallback", in: "", want: fallback},
		{name: "whitespace uses fallback", in: "  ", want: fallback},
		{name: "unix seconds", in: "1759449600", want: time.Unix(1759449600, 0).UTC()},
		{name: "rfc3339", in: "2026-10-01T12:30:00Z", want: time.Date(2026, 10, 1, 12, 30, 0, 0, time.UTC)},
		{name: "rfc3339 offset", in: "2026-10-01T12:30:00+02:00", want: time.Date(2026, 10, 1, 10, 30, 0, 0, time.UTC)},
		{name: "date", in: "2026-10-01", want: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)},
		{name: "date end of day", in: "2026-10-01", endOfDay: true, want: time.Date(2026, 10, 1, 23, 59, 59, 0, time.UTC)},
		{name: "end of day ignored for instants", in: "2026-10-01T12:30:00Z", endOfDay: true, want: time.Date(2026, 10, 1, 12, 30, 0, 0, time.UTC)},
		{name: "garbage", in: "yesterday", wantErr: true},
		{name: "bad date", in: "2026-13-01", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTimeParam(tt.in, fallback, tt.endOfDay)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("want error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func point(time, key string, cost float64, tokens int64) store.SeriesPoint {
	return store.SeriesPoint{
		Time: time, Key: key, Cost: cost,
		InputTokens: tokens, OutputTokens: tokens, TotalTokens: 2 * tokens, Requests: 1,
	}
}

func TestLimitSeries(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		pts, keys := limitSeries(nil, 3)
		if len(pts) != 0 || keys == nil || len(keys) != 0 {
			t.Fatalf("got %v %v; want empty points and non-nil empty keys", pts, keys)
		}
	})

	t.Run("no folding when under limit", func(t *testing.T) {
		in := []store.SeriesPoint{
			point("2026-01-02", "b", 1, 10),
			point("2026-01-01", "a", 3, 10),
		}
		pts, keys := limitSeries(in, 5)
		if want := []string{"a", "b"}; !reflect.DeepEqual(keys, want) {
			t.Errorf("keys = %v, want %v (by cost desc)", keys, want)
		}
		if pts[0].Time != "2026-01-01" || pts[1].Time != "2026-01-02" {
			t.Errorf("points not sorted by time: %v", pts)
		}
	})

	t.Run("folds remainder into other", func(t *testing.T) {
		in := []store.SeriesPoint{
			point("d1", "big", 10, 1),
			point("d1", "mid", 5, 1),
			point("d1", "small", 1, 2),
			point("d1", "tiny", 0.5, 3),
			point("d2", "small", 1, 4),
		}
		pts, keys := limitSeries(in, 2)
		if want := []string{"big", "mid", "other"}; !reflect.DeepEqual(keys, want) {
			t.Fatalf("keys = %v, want %v", keys, want)
		}
		var d1Other, d2Other *store.SeriesPoint
		for i := range pts {
			if pts[i].Key == "other" && pts[i].Time == "d1" {
				d1Other = &pts[i]
			}
			if pts[i].Key == "other" && pts[i].Time == "d2" {
				d2Other = &pts[i]
			}
		}
		if d1Other == nil || d1Other.Cost != 1.5 || d1Other.TotalTokens != 10 || d1Other.Requests != 2 {
			t.Errorf("d1 other = %+v, want cost 1.5, tokens 10, requests 2", d1Other)
		}
		if d2Other == nil || d2Other.Cost != 1 {
			t.Errorf("d2 other = %+v, want cost 1", d2Other)
		}
		if len(pts) != 4 {
			t.Errorf("len(points) = %d, want 4", len(pts))
		}
	})

	t.Run("ties broken by key", func(t *testing.T) {
		in := []store.SeriesPoint{point("d", "b", 1, 1), point("d", "a", 1, 1), point("d", "c", 1, 1)}
		_, keys := limitSeries(in, 1)
		if want := []string{"a", "other"}; !reflect.DeepEqual(keys, want) {
			t.Errorf("keys = %v, want %v", keys, want)
		}
	})
}

func TestRangeResponseEchoesUserFilter(t *testing.T) {
	rng := rangeInfo{From: time.Unix(0, 0), To: time.Unix(60, 0), Timezone: "UTC"}
	if _, ok := rangeResponse(rng)["user"]; ok {
		t.Error("user present without a filter")
	}
	rng.User = "u-1"
	if got := rangeResponse(rng)["user"]; got != "u-1" {
		t.Errorf("user = %v, want u-1", got)
	}
	if f := rng.filter(); f.UserID != "u-1" || f.From != 0 || f.To != 60 {
		t.Errorf("filter = %+v", f)
	}
}

func scopedRequest(t *testing.T, userID string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/usage", nil)
	return r.WithContext(context.WithValue(r.Context(), scopeKey{}, scope{userID: userID}))
}

func TestParseRangeScopedEnforcesCaller(t *testing.T) {
	s := &Server{cfg: config.Config{DefaultTimezone: "UTC"}}

	rng, err := s.parseRange(scopedRequest(t, "u-1"))
	if err != nil {
		t.Fatalf("no user param: %v", err)
	}
	if rng.User != "u-1" {
		t.Errorf("user = %q, want the caller's u-1 enforced", rng.User)
	}

	rng, err = s.parseRange(httptest.NewRequest(http.MethodGet, "/api/usage?user=u-2", nil))
	if err != nil || rng.User != "u-2" {
		t.Fatalf("unscoped request with user param: %v, %+v", err, rng)
	}

	r := httptest.NewRequest(http.MethodGet, "/api/usage?user=u-1", nil)
	rng, err = s.parseRange(r.WithContext(context.WithValue(r.Context(), scopeKey{}, scope{userID: "u-1"})))
	if err != nil || rng.User != "u-1" {
		t.Fatalf("own id: %v, %+v", err, rng)
	}

	r = httptest.NewRequest(http.MethodGet, "/api/usage?user=all", nil)
	_, err = s.parseRange(r.WithContext(context.WithValue(r.Context(), scopeKey{}, scope{userID: "u-1"})))
	if !errors.As(err, new(errForbidden)) {
		t.Errorf("user=all while scoped: err = %v, want errForbidden", err)
	}
}
