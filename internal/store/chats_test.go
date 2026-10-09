package store

import "testing"

func TestEdges125(t *testing.T) {
	for name, tc := range map[string]struct {
		edges       []float64
		first, last float64
		n           int
	}{
		"cost":   {costEdges, 0.0001, 1000, 22},
		"tokens": {tokenEdges, 10, 1e7, 19},
	} {
		e := tc.edges
		if len(e) != tc.n || e[0] != tc.first || e[len(e)-1] != tc.last {
			t.Errorf("%s edges: len %d [%v … %v], want len %d [%v … %v]", name, len(e), e[0], e[len(e)-1], tc.n, tc.first, tc.last)
		}
		for i := 1; i < len(e); i++ {
			if e[i] <= e[i-1] {
				t.Errorf("%s edges not increasing at %d: %v", name, i, e)
			}
		}
	}
	// Exact decimal values matter: they are compared with summed costs in SQL.
	if costEdges[3] != 0.001 || costEdges[8] != 0.05 {
		t.Errorf("cost edges not exact: %v", costEdges)
	}
}

func TestParseChatMetric(t *testing.T) {
	for _, v := range []string{"cost", "tokens"} {
		if m, ok := ParseChatMetric(v); !ok || string(m) != v {
			t.Errorf("ParseChatMetric(%q) = %q, %v", v, m, ok)
		}
	}
	if _, ok := ParseChatMetric("requests"); ok {
		t.Error("ParseChatMetric(requests) should fail")
	}
}
