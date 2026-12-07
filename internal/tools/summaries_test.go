package tools_test

import (
	"strings"
	"testing"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

// The first and last interval are often incomplete and would pull the average,
// minimum and percentile down.
func TestSummariesLeaveOutIncompleteIntervals(t *testing.T) {
	line := timeline(1, 100, 0, 200, 2)
	line.Average, line.Min, line.Max = []int64{60}, []int64{1}, []int64{200}
	out, ok := call(t, connect(t, &fakeAPI{lineResult: &line}), "traffic_over_time", nil)
	if !ok {
		t.Fatal(out)
	}
	// A quiet interval counts as the minimum.
	wantContains(t, out, `"average":100`, `"min":0`, `"max":200`, `"p95":190`)
}

func TestReportSaysWhenThePreviousRangeIsEmpty(t *testing.T) {
	line := timeline(0, 0, 0)
	calls := 0
	api := &fakeAPI{dimensions: reportDimensions, respond: simple, lineFor: func(q akvorado.LineQuery) akvorado.Line {
		calls++
		if q.End.Equal(now) {
			full := timeline(5, 5, 5)
			full.Average, full.Max = []int64{5}, []int64{5}
			return full
		}
		return line
	}}
	out, ok := call(t, connect(t, api), "traffic_report", map[string]any{"sections": []string{"exporters"}, "compare_previous": true})
	if !ok || calls != 2 {
		t.Fatalf("calls = %d, out = %s", calls, out)
	}
	wantContains(t, out, "no data for the summary of the previous range")
	if strings.Contains(out, "previous_average") {
		t.Errorf("compared with nothing: %s", out)
	}
}

// A hidden dimension looks absent, so the warning must not claim it is.
func TestReportDoesNotCallADimensionUnknown(t *testing.T) {
	out, ok := call(t, connect(t, &fakeAPI{respond: simple}), "traffic_report", map[string]any{"sections": []string{"countries"}})
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, "SrcCountry is not available")
}
