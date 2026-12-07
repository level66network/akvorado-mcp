package tools_test

import "testing"

func TestNegativeLimitsAreRefused(t *testing.T) {
	cases := map[string]map[string]any{
		"top_traffic":       {"dimensions": []string{"SrcAS"}, "limit": -1},
		"compare_traffic":   {"dimensions": []string{"SrcAS"}, "limit": -1},
		"traffic_over_time": {"limit": -1},
		"explain_spike":     {"limit": -1},
	}
	for tool, args := range cases {
		api := &fakeAPI{}
		out, ok := call(t, connect(t, api), tool, args)
		if ok {
			t.Errorf("%s accepted: %s", tool, out)
		}
		wantContains(t, out, "limit")
	}
}

// Akvorado picks the rows by rank_by. The bounds given for unlisted values only
// hold when that is the average, which is what gets compared.
func TestComparisonsRankByAverageOnly(t *testing.T) {
	out, ok := call(t, connect(t, &fakeAPI{}), "compare_traffic",
		map[string]any{"dimensions": []string{"SrcAS"}, "rank_by": "max"})
	if ok {
		t.Errorf("accepted: %s", out)
	}
	wantContains(t, out, "rank_by")
}

func TestInvalidRangesAreRefusedByEveryTool(t *testing.T) {
	one := []string{"SrcAS"}
	cases := map[string]map[string]any{
		"compare_traffic":   {"dimensions": one, "last": "soon"},
		"traffic_report":    {"last": "soon"},
		"explain_spike":     {"last": "soon"},
		"traffic_over_time": {"last": "soon"},
		"top_traffic":       {"dimensions": one, "last": "soon"},
	}
	for tool, args := range cases {
		out, ok := call(t, connect(t, &fakeAPI{}), tool, args)
		if ok {
			t.Errorf("%s accepted: %s", tool, out)
		}
		wantContains(t, out, "duration")
	}
}
