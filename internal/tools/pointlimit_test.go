package tools_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

// manySeries is a line graph of the given size.
func manySeries(rows, intervals int) akvorado.Line {
	line := akvorado.Line{}
	for i := range intervals {
		line.Time = append(line.Time, now.Add(time.Duration(i-intervals)*time.Minute))
	}
	for range rows {
		line.Rows = append(line.Rows, []string{"64500: Example"})
		line.Points = append(line.Points, make([]int64, intervals))
		line.Axis = append(line.Axis, 1)
		for _, statistic := range []*[]int64{&line.Average, &line.Min, &line.Max, &line.Last, &line.P95} {
			*statistic = append(*statistic, 0)
		}
	}
	return line
}

type sized struct {
	Times  []string `json:"times"`
	Series []struct {
		Points []int64 `json:"points"`
	} `json:"series"`
	Warnings []string `json:"warnings"`
}

func overTime(t *testing.T, line akvorado.Line, args map[string]any) sized {
	t.Helper()
	out, ok := call(t, connect(t, &fakeAPI{lineResult: &line}), "traffic_over_time", args)
	if !ok {
		t.Fatal(out)
	}
	var result sized
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPointsAreReturnedUpToTheLimit(t *testing.T) {
	result := overTime(t, manySeries(4, 500), map[string]any{"include_points": true})
	if len(result.Times) != 500 || len(result.Series) != 4 || len(result.Series[3].Points) != 500 || len(result.Warnings) != 0 {
		t.Errorf("times = %d, series = %d, warnings = %q", len(result.Times), len(result.Series), result.Warnings)
	}
}

// Akvorado can return more intervals than asked for, so the answer counts.
func TestTooManyPointsAreLeftOut(t *testing.T) {
	result := overTime(t, manySeries(3, 667), map[string]any{
		"include_points": true, "compare_previous": true, "last": "30d",
	})
	if len(result.Times) != 0 || len(result.Series) != 3 {
		t.Fatalf("times = %d, series = %d", len(result.Times), len(result.Series))
	}
	for _, s := range result.Series {
		if len(s.Points) != 0 {
			t.Errorf("%d points returned", len(s.Points))
		}
	}
	// The warning about the previous period stays.
	if len(result.Warnings) != 2 {
		t.Fatalf("warnings = %q", result.Warnings)
	}
	for _, part := range []string{"3 series", "667 intervals", "2000", "points", "limit", "both_directions", "compare_previous"} {
		if !strings.Contains(result.Warnings[1], part) {
			t.Errorf("warning %q lacks %q", result.Warnings[1], part)
		}
	}
}

func TestSummariesAloneAreNotLimited(t *testing.T) {
	if result := overTime(t, manySeries(5, 500), nil); len(result.Warnings) != 0 {
		t.Errorf("warnings = %q", result.Warnings)
	}
}

// A chart sends no points to the model, so it can draw any number.
func TestChartsDrawMoreThanTheLimit(t *testing.T) {
	line := manySeries(16, 200)
	text, image, failed := chartResult(t, &fakeAPI{lineResult: &line}, map[string]any{"dimensions": []string{"SrcAS"}})
	if failed || image == nil || strings.Contains(text, "left out") {
		t.Errorf("failed = %v, text = %s", failed, text)
	}
}
