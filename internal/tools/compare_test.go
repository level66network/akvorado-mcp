package tools_test

import (
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

func table(rows map[string]int64) akvorado.Table {
	out := akvorado.Table{}
	for value, xps := range rows {
		out.Rows = append(out.Rows, []string{value})
		out.Xps = append(out.Xps, xps)
		out.Axis = append(out.Axis, 1)
	}
	return out
}

func TestCompareTrafficWindows(t *testing.T) {
	cases := []struct {
		name      string
		args      map[string]any
		baseStart time.Time
	}{
		{"preceding window", map[string]any{"last": "1h"}, now.Add(-2 * time.Hour)},
		{"a day earlier", map[string]any{"last": "1h", "baseline_offset": "1d"}, now.Add(-25 * time.Hour)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := &fakeAPI{}
			args := map[string]any{"dimensions": []string{"SrcAS"}}
			for k, v := range tc.args {
				args[k] = v
			}
			if out, ok := call(t, connect(t, api), "compare_traffic", args); !ok {
				t.Fatal(out)
			}
			if len(api.asked) != 2 {
				t.Fatalf("queries = %d", len(api.asked))
			}
			current, baseline := api.asked[0], api.asked[1]
			if !current.End.Equal(now) || !current.Start.Equal(now.Add(-time.Hour)) {
				t.Errorf("current = %v - %v", current.Start, current.End)
			}
			if !baseline.Start.Equal(tc.baseStart) || baseline.End.Sub(baseline.Start) != time.Hour {
				t.Errorf("baseline = %v - %v", baseline.Start, baseline.End)
			}
			// Both windows rank as many rows as the instance allows.
			if current.Limit != 50 || baseline.Limit != 50 {
				t.Errorf("limits = %d, %d", current.Limit, baseline.Limit)
			}
		})
	}
}

func TestCompareTrafficRanksChanges(t *testing.T) {
	api := &fakeAPI{tables: []akvorado.Table{
		table(map[string]int64{"grew": 900, "steady": 500, "new": 300}),
		table(map[string]int64{"grew": 100, "steady": 500, "gone": 600}),
	}}
	out, ok := call(t, connect(t, api), "compare_traffic", map[string]any{"dimensions": []string{"SrcAS"}, "limit": 3})
	if !ok {
		t.Fatal(out)
	}
	grew := `{"baseline":100,"change":800,"current":900,"readable_change":"+800 bit/s","values":{"SrcAS":"grew"}}`
	gone := `{"baseline":600,"change":-600,"current":0,"readable_change":"-600 bit/s","values":{"SrcAS":"gone"}}`
	added := `{"baseline":0,"change":300,"current":300,"readable_change":"+300 bit/s","values":{"SrcAS":"new"}}`
	wantContains(t, out, grew, gone, added,
		`"total":{"baseline":1200,"change":500,"current":1700,"readable_change":"+500 bit/s"}`)
	if first, second, third := strings.Index(out, grew), strings.Index(out, gone), strings.Index(out, added); !(first < second && second < third) {
		t.Errorf("not ordered by size of change: %s", out)
	}
	if strings.Contains(out, "steady") {
		t.Errorf("limit not applied: %s", out)
	}
}

// A value missing from a truncated window is not zero: it only is known to be at
// most the smallest of the top rows, so the change is a lower bound.
func TestCompareTrafficBoundsMissingValues(t *testing.T) {
	api := &fakeAPI{tables: []akvorado.Table{
		table(map[string]int64{"new": 900, "Other": 50}),
		table(map[string]int64{"old": 400, "Other": 700}),
	}}
	out, ok := call(t, connect(t, api), "compare_traffic", map[string]any{"dimensions": []string{"SrcAS"}})
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out,
		`{"baseline":400,"baseline_is_upper_bound":true,"change":500,"current":900,"readable_change":"+500 bit/s","values":{"SrcAS":"new"}}`,
		`{"baseline":400,"change":-350,"current":50,"current_is_upper_bound":true,"readable_change":"-350 bit/s","values":{"SrcAS":"old"}}`,
		`"total":{"baseline":1100,"change":-150,"current":950,"readable_change":"-150 bit/s"}`)
	if strings.Contains(out, `"SrcAS":"Other"`) {
		t.Errorf("the Other row is not a value: %s", out)
	}
}

// When the bound is larger than the value itself, nothing is known to have
// changed.
func TestCompareTrafficDropsUnprovenChanges(t *testing.T) {
	api := &fakeAPI{tables: []akvorado.Table{
		table(map[string]int64{"small": 10, "Other": 5}),
		table(map[string]int64{"big": 400, "Other": 700}),
	}}
	out, ok := call(t, connect(t, api), "compare_traffic", map[string]any{"dimensions": []string{"SrcAS"}})
	if !ok {
		t.Fatal(out)
	}
	if strings.Contains(out, `"small"`) {
		t.Errorf("unproven change reported: %s", out)
	}
}

func TestCompareTrafficWarnsAboutEmptyWindow(t *testing.T) {
	api := &fakeAPI{tables: []akvorado.Table{table(map[string]int64{"a": 1}), {}}}
	out, ok := call(t, connect(t, api), "compare_traffic", map[string]any{"dimensions": []string{"SrcAddr"}})
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, "baseline window returned no data")
}

func TestCompareTrafficRejects(t *testing.T) {
	cases := map[string]map[string]any{
		"minItems":          {"dimensions": []string{}},
		"/properties/units": {"dimensions": []string{"SrcAS"}, "units": "inl2%"},
		"duration":          {"dimensions": []string{"SrcAS"}, "baseline_offset": "soon"},
		"overlap":           {"dimensions": []string{"SrcAS"}, "last": "2h", "baseline_offset": "1h"},
	}
	for want, args := range cases {
		out, ok := call(t, connect(t, &fakeAPI{}), "compare_traffic", args)
		if ok {
			t.Errorf("%v succeeded", args)
		}
		wantContains(t, out, want)
	}
}
