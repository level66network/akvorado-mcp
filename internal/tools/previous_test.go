package tools_test

import (
	"strings"
	"testing"
)

// The console picks how far back the previous period lies. Say so, and say when
// it overlaps the requested range.
func TestPreviousPeriodIsDescribed(t *testing.T) {
	cases := []struct {
		last, name, start string
		overlaps          bool
	}{
		{"30m", "one hour", "2026-03-10T10:30:00Z", false},
		{"90m", "one hour", "2026-03-10T09:30:00Z", true},
		{"6h", "one day", "2026-03-09T06:00:00Z", false},
		{"3d", "one week", "2026-02-28T12:00:00Z", false},
		{"20d", "4 weeks", "2026-01-21T12:00:00Z", false},
		{"60d", "one year", "2025-01-09T12:00:00Z", false},
	}
	for _, tc := range cases {
		out, ok := call(t, connect(t, &fakeAPI{}), "traffic_over_time",
			map[string]any{"last": tc.last, "compare_previous": true})
		if !ok {
			t.Fatal(out)
		}
		wantContains(t, out, `"shifted_by":"`+tc.name+`"`, `"start":"`+tc.start+`"`)
		if strings.Contains(out, "overlaps") != tc.overlaps {
			t.Errorf("%s: overlap warning wrong: %s", tc.last, out)
		}
	}
}
