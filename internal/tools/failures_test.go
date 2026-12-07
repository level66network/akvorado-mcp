package tools_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/tools"
)

// With nothing to compare there is no spike to report, and one warning per
// reason says why.
func TestExplainSpikeWithNothingToCompare(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: func(akvorado.TableQuery) (akvorado.Table, error) {
		return akvorado.Table{}, nil
	}}
	e := explain(t, api, lastTenMinutes)
	if e.Found || e.Note == "" || e.Total != nil {
		t.Errorf("explanation = %+v", e)
	}
	if len(e.Warnings) != 2 {
		t.Fatalf("warnings = %q", e.Warnings)
	}
	for i, window := range []string{"baseline", "requested"} {
		if !strings.Contains(e.Warnings[i], window+" window returned no data") ||
			!strings.Contains(e.Warnings[i], "source_asns, destination_asns") {
			t.Errorf("warning = %q", e.Warnings[i])
		}
	}
}

func TestExplainSpikeSearchesWithinARangeCapBelowAMinute(t *testing.T) {
	line := timeline(100, 101, 99, 110, 100, 102, 98, 100)
	api := &fakeAPI{dimensions: []string{"SrcAS"}, lineResult: &line}
	session := connectWith(t, api, tools.Options{Now: clock, MaxRange: 30 * time.Second})
	if out, ok := call(t, session, "explain_spike", nil); !ok {
		t.Fatal(out)
	}
	if span := api.line.End.Sub(api.line.Start); span != 30*time.Second {
		t.Errorf("searched %s", span)
	}
}

func TestReportKeepsRankingsWhenThePreviousRangeFails(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: func(q akvorado.TableQuery) (akvorado.Table, error) {
		if !q.End.Equal(now) {
			return akvorado.Table{}, errors.New("database down")
		}
		return simple(q)
	}}
	r := runReport(t, api, map[string]any{"sections": []string{"asns"}, "compare_previous": true})
	if r.names() != "source_asns destination_asns" || r.Rankings[0].Entries[0].Change != nil {
		t.Errorf("rankings = %+v", r.Rankings)
	}
	if len(r.Warnings) != 2 || !strings.Contains(r.Warnings[0], "database down") {
		t.Errorf("warnings = %q", r.Warnings)
	}
}

func TestReportKeepsTheSummaryWhenThePreviousRangeFails(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: simple}
	api.lineError = func(q akvorado.LineQuery) error {
		if !q.End.Equal(now) {
			return errors.New("database down")
		}
		return nil
	}
	r := runReport(t, api, map[string]any{"sections": []string{"exporters"}, "compare_previous": true})
	if r.Summary == nil || r.Summary.Previous != nil || len(r.Rankings) != 1 {
		t.Fatalf("report = %+v", r)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "database down") {
		t.Errorf("warnings = %q", r.Warnings)
	}
}

// Rankings run in their own goroutines, where a panic would end the process.
func TestPanickingRankingBecomesAWarning(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: func(q akvorado.TableQuery) (akvorado.Table, error) {
		if q.Dimensions[0] == "DstAS" {
			panic("boom")
		}
		return simple(q)
	}}
	r := runReport(t, api, map[string]any{"sections": []string{"asns"}})
	if r.names() != "source_asns" || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "destination_asns failed: internal error") {
		t.Errorf("rankings = %q, warnings = %q", r.names(), r.Warnings)
	}
}

func TestPanickingComparisonBecomesAWarning(t *testing.T) {
	api := &fakeAPI{dimensions: []string{"SrcAS", "DstAS"}, respond: func(q akvorado.TableQuery) (akvorado.Table, error) {
		if q.Dimensions[0] == "DstAS" {
			panic("boom")
		}
		if q.End.Equal(now) {
			return rows(q, "attacker", 900, "steady", 100), nil
		}
		return rows(q, "attacker", 100, "steady", 100), nil
	}}
	e := explain(t, api, lastTenMinutes)
	if !e.Found || !strings.Contains(strings.Join(e.Warnings, "\n"), "destination_asns failed: internal error") {
		t.Errorf("explanation = %+v", e)
	}
}

func TestDescribeSchemaTellsTheMaximumRange(t *testing.T) {
	session := connectWith(t, &fakeAPI{}, tools.Options{Now: clock, MaxRange: 48 * time.Hour})
	out, ok := call(t, session, "describe_schema", nil)
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, `"max_range":"48h0m0s"`)
	out, ok = call(t, connect(t, &fakeAPI{}), "describe_schema", nil)
	if !ok || strings.Contains(out, "max_range") {
		t.Errorf("without a limit: %s", out)
	}
}
