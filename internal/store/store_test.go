package store

// Integration tests against a real Postgres. They run when TEST_DATABASE_URL
// points at a server where the user may create databases (the dev compose db
// qualifies; `make test` sets it up). Each run creates and drops its own
// database, loads the dev mock schema, and inserts the fixtures below.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var testStore *Store

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	admin := os.Getenv("TEST_DATABASE_URL")
	if admin == "" {
		return m.Run()
	}
	ctx := context.Background()
	name := fmt.Sprintf("owui_test_%d", time.Now().UnixNano())

	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect TEST_DATABASE_URL:", err)
		return 1
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		fmt.Fprintln(os.Stderr, "create test database:", err)
		return 1
	}
	defer conn.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")

	u, err := url.Parse(admin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "parse TEST_DATABASE_URL:", err)
		return 1
	}
	u.Path = "/" + name
	if err := setupDatabase(ctx, u.String()); err != nil {
		fmt.Fprintln(os.Stderr, "set up test database:", err)
		return 1
	}
	testStore, err = New(ctx, u.String())
	if err != nil {
		fmt.Fprintln(os.Stderr, "open store:", err)
		return 1
	}
	defer testStore.Close()
	return m.Run()
}

func setupDatabase(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	for _, f := range []string{"../../dev/db/initdb/01-schema.sql", "../../dev/db/initdb/02-mock.sql", "testdata/fixtures.sql"} {
		sql, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		// No arguments: the simple protocol allows multiple statements.
		if _, err := conn.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
	}
	return nil
}

func requireDB(t *testing.T) *Store {
	t.Helper()
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	return testStore
}

// January 2026 contains all in-range fixtures; see testdata/fixtures.sql.
var (
	janFrom = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	janTo   = time.Date(2026, 1, 31, 23, 59, 59, 0, time.UTC).Unix()
	marFrom = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC).Unix()
	marTo   = time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC).Unix()
	jan     = Filter{From: janFrom, To: janTo}
)

func approx(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestSessionsAreReadOnly(t *testing.T) {
	s := requireDB(t)
	ctx := context.Background()
	_, err := s.pool.Exec(ctx, `UPDATE model SET name = 'x' WHERE id = 'gpt-4o'`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "25006" {
		t.Fatalf("UPDATE: err = %v, want read_only_sql_transaction (25006)", err)
	}
	var ro string
	if err := s.pool.QueryRow(ctx, "SHOW transaction_read_only").Scan(&ro); err != nil || ro != "on" {
		t.Errorf("transaction_read_only = %q, %v; want on", ro, err)
	}
}

func TestSummary(t *testing.T) {
	s := requireDB(t)
	got, err := s.Summary(context.Background(), jan)
	if err != nil {
		t.Fatal(err)
	}
	// String cost and missing cost count as 0 (and as uncosted); the December
	// message is out of range.
	approx(t, "cost", got.Cost, 2.9)
	want := Totals{Cost: got.Cost, InputTokens: 3430, OutputTokens: 872, TotalTokens: 4302, Requests: 7, Users: 2, Chats: 4, UncostedRequests: 2}
	if got != want {
		t.Errorf("Summary = %+v, want %+v", got, want)
	}
}

func TestBreakdownByModel(t *testing.T) {
	s := requireDB(t)
	rows, err := s.Breakdown(context.Background(), ByModel, jan, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = r.Key
	}
	if want := "claude-sonnet-4,gpt-4o,unknown,llama3.1:8b"; strings.Join(keys, ",") != want {
		t.Fatalf("keys = %v, want %s (cost desc)", keys, want)
	}
	approx(t, "claude cost", rows[0].Cost, 2.05)
	approx(t, "gpt-4o cost", rows[1].Cost, 0.75)
	if r := rows[1]; r.Requests != 3 || r.InputTokens != 1110 || r.TotalTokens != 1365 || r.Chats != 2 || r.Users != 2 {
		t.Errorf("gpt-4o row = %+v", r)
	}
	if r := rows[0]; r.InputTokens != 2000 || r.OutputTokens != 507 {
		t.Errorf("claude row = %+v: non-numeric input_tokens should count as 0", r)
	}
	// Named, deleted (no entry), NULL model, empty name.
	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = r.Label
	}
	if want := "claude-sonnet-4,GPT-4o,unknown,llama3.1:8b"; strings.Join(labels, ",") != want {
		t.Errorf("labels = %v, want %s", labels, want)
	}
}

func TestBreakdownByUserUsesNames(t *testing.T) {
	s := requireDB(t)
	rows, err := s.Breakdown(context.Background(), ByUser, jan, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want 2", rows)
	}
	if rows[0].Key != "u-a" || rows[0].Label != "Alice" {
		t.Errorf("row 0 = %+v, want u-a labelled Alice", rows[0])
	}
	if rows[1].Key != "u-b" || rows[1].Label != "bob@example.test" {
		t.Errorf("row 1 = %+v, want u-b labelled by email (empty name)", rows[1])
	}
	approx(t, "alice cost", rows[0].Cost, 2.8)
}

func TestBreakdownByDayHonorsTimezone(t *testing.T) {
	s := requireDB(t)
	ctx := context.Background()

	utc, err := s.Breakdown(ctx, ByDay, jan, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(utc) != 1 || utc[0].Key != "2026-01-10" {
		t.Fatalf("UTC rows = %+v, want a single 2026-01-10 row", utc)
	}

	oslo, err := s.Breakdown(ctx, ByDay, jan, "Europe/Oslo")
	if err != nil {
		t.Fatal(err)
	}
	if len(oslo) != 2 || oslo[0].Key != "2026-01-11" || oslo[1].Key != "2026-01-10" {
		t.Fatalf("Oslo rows = %+v, want 2026-01-11 then 2026-01-10", oslo)
	}
	approx(t, "Oslo 01-11 cost", oslo[0].Cost, 2.0)
}

func TestTimeseriesHourly(t *testing.T) {
	s := requireDB(t)
	pts, err := s.Timeseries(context.Background(), ByModel, IntervalHour, jan, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range pts {
		if p.Time == "2026-01-10T23:00" && p.Key == "claude-sonnet-4" {
			found = true
			approx(t, "23:00 claude cost", p.Cost, 2.0)
		}
	}
	if !found {
		t.Errorf("no 2026-01-10T23:00 claude-sonnet-4 point in %+v", pts)
	}
}

func TestModels(t *testing.T) {
	s := requireDB(t)
	got, err := s.Models(context.Background(), jan)
	if err != nil {
		t.Fatal(err)
	}
	if want := "claude-sonnet-4,gpt-4o,llama3.1:8b"; strings.Join(got, ",") != want {
		t.Errorf("Models = %v, want %s", got, want)
	}

	// Scoped to Bob: c2 (llama) and c3 (gpt-4o; the NULL-model row is not a
	// distinct model id).
	got, err = s.Models(context.Background(), Filter{From: janFrom, To: janTo, UserID: "u-b"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "gpt-4o,llama3.1:8b"; strings.Join(got, ",") != want {
		t.Errorf("Models(u-b) = %v, want %s", got, want)
	}
}

func TestUsers(t *testing.T) {
	s := requireDB(t)
	got, err := s.Users(context.Background(), jan)
	if err != nil {
		t.Fatal(err)
	}
	// Ordered by label; Bob has an empty name.
	want := []UserRef{{ID: "u-a", Label: "Alice"}, {ID: "u-b", Label: "bob@example.test"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Users = %+v, want %+v", got, want)
	}

	// Scoped to Bob: only the caller is listed.
	got, err = s.Users(context.Background(), Filter{From: janFrom, To: janTo, UserID: "u-b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != (UserRef{ID: "u-b", Label: "bob@example.test"}) {
		t.Errorf("Users(u-b) = %+v, want only bob", got)
	}

	// An unknown user id yields no rows, not everyone.
	got, err = s.Users(context.Background(), Filter{From: janFrom, To: janTo, UserID: "nobody"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("Users(nobody) = %+v, want none", got)
	}
}

func TestUserByIdentity(t *testing.T) {
	s := requireDB(t)
	ctx := context.Background()
	for identity, want := range map[string]string{
		"u-a":                "Alice",
		"ALICE@example.test": "Alice",
		"bob@example.test":   "bob@example.test",
	} {
		got, err := s.UserByIdentity(ctx, identity)
		if err != nil || got == nil || got.Label != want {
			t.Errorf("UserByIdentity(%q) = %+v, %v; want %s", identity, got, err, want)
		}
	}
	if got, err := s.UserByIdentity(ctx, "nobody@example.test"); got != nil || err != nil {
		t.Errorf("unknown identity = %+v, %v; want nil", got, err)
	}
}

func TestCanViewAllUsers(t *testing.T) {
	s := requireDB(t)
	ctx := context.Background()
	for userID, want := range map[string]bool{"u-a": false, "u-b": true} {
		got, err := s.CanViewAllUsers(ctx, userID)
		if err != nil || got != want {
			t.Errorf("CanViewAllUsers(%q) = %v, %v; want %v", userID, got, err, want)
		}
	}
}

func TestUserFilter(t *testing.T) {
	s := requireDB(t)
	ctx := context.Background()
	bob := Filter{From: janFrom, To: janTo, UserID: "u-b"}

	// Bob: c2 (llama, no cost) and c3 (string cost, then 0.10 on NULL model).
	got, err := s.Summary(ctx, bob)
	if err != nil {
		t.Fatal(err)
	}
	approx(t, "bob cost", got.Cost, 0.10)
	if got.Requests != 3 || got.Users != 1 || got.Chats != 2 || got.UncostedRequests != 2 || got.TotalTokens != 445 {
		t.Errorf("bob totals = %+v", got)
	}

	rows, err := s.Breakdown(ctx, ByModel, bob, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = r.Key
	}
	if want := "unknown,gpt-4o,llama3.1:8b"; strings.Join(keys, ",") != want {
		t.Errorf("bob models = %v, want %s", keys, want)
	}

	pts, err := s.Timeseries(ctx, ByModel, IntervalHour, bob, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 3 {
		t.Errorf("bob points = %+v, want 3", pts)
	}

	st, err := s.ChatStats(ctx, ChatMetricCost, bob)
	if err != nil {
		t.Fatal(err)
	}
	if st.Count != 2 {
		t.Errorf("bob chats = %d, want 2", st.Count)
	}
	buckets, err := s.ChatBuckets(ctx, ChatMetricCost, bob)
	if err != nil {
		t.Fatal(err)
	}
	checkBuckets(t, buckets, []bucketWant{{0, 0, 1}, {0.1, 0.2, 1}})

	none, err := s.Summary(ctx, Filter{From: janFrom, To: janTo, UserID: "nobody"})
	if err != nil {
		t.Fatal(err)
	}
	if none.Requests != 0 {
		t.Errorf("unknown user totals = %+v, want empty", none)
	}
}

func TestModelImage(t *testing.T) {
	s := requireDB(t)
	ctx := context.Background()
	got, err := s.ModelImage(ctx, "gpt-4o")
	if err != nil || !strings.HasPrefix(got, "data:image/png;base64,") {
		t.Errorf("gpt-4o image = %.40q, %v", got, err)
	}
	// No image, deleted model, malformed meta.
	for _, id := range []string{"llama3.1:8b", "claude-sonnet-4", "broken"} {
		if got, err := s.ModelImage(ctx, id); got != "" || err != nil {
			t.Errorf("%s image = %.40q, %v; want empty", id, got, err)
		}
	}
}

func TestChatStats(t *testing.T) {
	s := requireDB(t)
	// Per-chat cost in January: c1 0.75, c2 0, c3 0.1, c4 2.05.
	st, err := s.ChatStats(context.Background(), ChatMetricCost, jan)
	if err != nil {
		t.Fatal(err)
	}
	if st.Count != 4 {
		t.Fatalf("count = %d, want 4", st.Count)
	}
	approx(t, "mean", st.Mean, 0.725)
	approx(t, "median", st.Median, 0.425)
	approx(t, "max", st.Max, 2.05)
	approx(t, "top 10% share", st.Top10Share, 2.05/2.9)
	approx(t, "top 1% share", st.Top1Share, 2.05/2.9)

	empty, err := s.ChatStats(context.Background(), ChatMetricCost, Filter{From: 0, To: 1})
	if err != nil {
		t.Fatal(err)
	}
	if empty != (ChatStats{}) {
		t.Errorf("empty range stats = %+v, want zero value", empty)
	}
}

type bucketWant struct {
	min   float64
	max   float64 // -1 for open-ended
	chats int64
}

func checkBuckets(t *testing.T, got []ChatBucket, want []bucketWant) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d buckets, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		gotMax := -1.0
		if g.Max != nil {
			gotMax = *g.Max
		}
		if g.Min != w.min || gotMax != w.max || g.Chats != w.chats {
			t.Errorf("bucket %d = [%v, %v) %d chats, want [%v, %v) %d chats", i, g.Min, gotMax, g.Chats, w.min, w.max, w.chats)
		}
	}
}

func TestChatBucketsCost(t *testing.T) {
	s := requireDB(t)
	got, err := s.ChatBuckets(context.Background(), ChatMetricCost, jan)
	if err != nil {
		t.Fatal(err)
	}
	// Zero bucket first; c3 (exactly 0.1) lands in [0.1, 0.2); interior empty
	// buckets are kept.
	checkBuckets(t, got, []bucketWant{
		{0, 0, 1},
		{0.1, 0.2, 1},
		{0.2, 0.5, 0},
		{0.5, 1, 1},
		{1, 2, 0},
		{2, 5, 1},
	})
	if got[0].TotalTokens != 400 || got[0].Requests != 1 {
		t.Errorf("zero bucket = %+v, want c2's 400 tokens, 1 request", got[0])
	}
}

func TestChatBucketsTokens(t *testing.T) {
	s := requireDB(t)
	got, err := s.ChatBuckets(context.Background(), ChatMetricTokens, jan)
	if err != nil {
		t.Fatal(err)
	}
	// Per-chat tokens: c3 45, c2 400, c1 1350, c4 2507.
	checkBuckets(t, got, []bucketWant{
		{20, 50, 1},
		{50, 100, 0},
		{100, 200, 0},
		{200, 500, 1},
		{500, 1000, 0},
		{1000, 2000, 1},
		{2000, 5000, 1},
	})
}

func TestChatBucketsOpenEnds(t *testing.T) {
	s := requireDB(t)
	got, err := s.ChatBuckets(context.Background(), ChatMetricCost, Filter{From: marFrom, To: marTo})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(costEdges)+1 {
		t.Fatalf("got %d buckets, want all %d", len(got), len(costEdges)+1)
	}
	first, last := got[0], got[len(got)-1]
	if first.Min != 0 || first.Max == nil || *first.Max != costEdges[0] || first.Chats != 1 {
		t.Errorf("first bucket = %+v, want [0, %v) with 1 chat", first, costEdges[0])
	}
	if last.Min != 1000 || last.Max != nil || last.Chats != 1 {
		t.Errorf("last bucket = %+v, want [1000, ∞) with 1 chat", last)
	}

	none, err := s.ChatBuckets(context.Background(), ChatMetricCost, Filter{From: 0, To: 1})
	if err != nil {
		t.Fatal(err)
	}
	if none == nil || len(none) != 0 {
		t.Errorf("empty range buckets = %#v, want non-nil empty slice", none)
	}
}
