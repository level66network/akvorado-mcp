package tools_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

type explanation struct {
	Found bool   `json:"spike_found"`
	Note  string `json:"note"`
	Spike *struct {
		Start time.Time `json:"start"`
		End   time.Time `json:"end"`
	} `json:"spike_range"`
	Baseline *struct {
		Start time.Time `json:"start"`
		End   time.Time `json:"end"`
	} `json:"baseline_range"`
	Total *struct {
		Current  int64 `json:"current"`
		Baseline int64 `json:"baseline"`
		Change   int64 `json:"change"`
	} `json:"total"`
	Findings []struct {
		Name         string `json:"name"`
		Contributors []struct {
			Values map[string]string `json:"values"`
			Change int64             `json:"change"`
			Share  float64           `json:"share_of_increase_percent"`
		} `json:"contributors"`
	} `json:"findings"`
	Warnings []string `json:"warnings"`
}

// timeline answers line queries with one total per five minutes, ending now.
func timeline(values ...int64) akvorado.Line {
	line := akvorado.Line{
		Rows: [][]string{{}}, Points: [][]int64{values}, Axis: []int{1},
		Average: []int64{0}, Min: []int64{0}, Max: []int64{0}, Last: []int64{0}, P95: []int64{0},
	}
	for i := range values {
		line.Time = append(line.Time, now.Add(time.Duration(i-len(values))*5*time.Minute))
	}
	return line
}

func spikeAt(q akvorado.TableQuery) bool { return q.End.After(now.Add(-20 * time.Minute)) }

// attacker grows during the spike; steady does not, and DstAS explains less.
func spikeTraffic(q akvorado.TableQuery) (akvorado.Table, error) {
	if q.Dimensions[0] == "SrcAS" {
		if spikeAt(q) {
			return rows(q, "attacker", 900, "steady", 100), nil
		}
		return rows(q, "attacker", 100, "steady", 100), nil
	}
	if spikeAt(q) {
		return rows(q, "one", 600, "two", 400), nil
	}
	return rows(q, "one", 100, "two", 100), nil
}

func explain(t *testing.T, api *fakeAPI, args map[string]any) explanation {
	t.Helper()
	out, ok := call(t, connect(t, api), "explain_spike", args)
	if !ok {
		t.Fatal(out)
	}
	var e explanation
	if err := json.Unmarshal([]byte(out), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestExplainSpikeFindsAndExplainsTheSpike(t *testing.T) {
	line := timeline(10, 200, 210, 190, 200, 205, 195, 900, 1000, 880, 200, 50)
	api := &fakeAPI{dimensions: []string{"DstAS", "SrcAS"}, lineResult: &line, respond: spikeTraffic}
	e := explain(t, api, nil)
	if !e.Found || e.Spike == nil {
		t.Fatalf("explanation = %+v", e)
	}
	// Points 7 to 9 are above half the peak.
	if !e.Spike.Start.Equal(now.Add(-25*time.Minute)) || !e.Spike.End.Equal(now.Add(-10*time.Minute)) {
		t.Errorf("spike = %v", *e.Spike)
	}
	// Three times the spike, at least 30 minutes, right before it.
	if !e.Baseline.End.Equal(e.Spike.Start) || e.Baseline.End.Sub(e.Baseline.Start) != 45*time.Minute {
		t.Errorf("baseline = %v", *e.Baseline)
	}
	if e.Total.Change != 800 {
		t.Errorf("total = %+v", *e.Total)
	}
	// Findings keep a fixed order, AS numbers first.
	if len(e.Findings) != 2 || e.Findings[0].Name != "source_asns" {
		t.Fatalf("findings = %+v", e.Findings)
	}
	top := e.Findings[0].Contributors
	if len(top) != 1 || top[0].Values["SrcAS"] != "attacker" || top[0].Change != 800 || top[0].Share != 100 {
		t.Errorf("contributors = %+v", top)
	}
}

func TestExplainSpikeUsesTheGivenWindowAndFilter(t *testing.T) {
	api := &fakeAPI{dimensions: []string{"SrcAS"}, respond: spikeTraffic}
	e := explain(t, api, map[string]any{
		"spike_start": "2026-03-10T11:50:00Z", "spike_end": "2026-03-10T12:00:00Z",
		"baseline_offset": "1d", "filter": "InIfBoundary = external",
	})
	if !e.Found || e.Baseline.End.Sub(e.Baseline.Start) != 10*time.Minute || e.Spike.Start.Sub(e.Baseline.Start) != 24*time.Hour {
		t.Errorf("explanation = %+v", e)
	}
	for _, q := range api.asked {
		if q.Filter != "InIfBoundary = external" {
			t.Errorf("filter = %q", q.Filter)
		}
	}
	if api.line.Points != 0 {
		t.Error("searched for a spike although the window was given")
	}
}

func TestExplainSpikeWithoutSpike(t *testing.T) {
	line := timeline(100, 101, 99, 110, 100, 102, 98, 100)
	api := &fakeAPI{dimensions: []string{"SrcAS"}, lineResult: &line}
	e := explain(t, api, nil)
	if e.Found || e.Note == "" || len(api.asked) != 0 {
		t.Errorf("explanation = %+v, queries = %d", e, len(api.asked))
	}
}

func TestExplainSpikeWarnsWithoutBaseline(t *testing.T) {
	api := &fakeAPI{dimensions: []string{"SrcAS"}, respond: func(q akvorado.TableQuery) (akvorado.Table, error) {
		if q.End.Equal(now) {
			return rows(q, "a", 10), nil
		}
		return akvorado.Table{}, nil
	}}
	out, ok := call(t, connect(t, api), "explain_spike", map[string]any{
		"spike_start": "2026-03-10T11:50:00Z", "spike_end": "2026-03-10T12:00:00Z",
	})
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, "baseline window returned no data")
	if strings.Contains(out, "share_of_increase") {
		t.Errorf("compared with nothing: %s", out)
	}
}

func TestExplainSpikeRejects(t *testing.T) {
	cases := map[string]map[string]any{
		"both":              {"spike_start": "2026-03-10T11:50:00Z"},
		"/properties/units": {"units": "inl2%"},
		"after":             {"spike_start": "2026-03-10T11:50:00Z", "spike_end": "2026-03-10T11:00:00Z"},
		"database":          {"spike_start": "2026-03-10T11:50:00Z", "spike_end": "2026-03-10T12:00:00Z"},
	}
	for want, args := range cases {
		api := &fakeAPI{dimensions: []string{"SrcAS"}, respond: func(akvorado.TableQuery) (akvorado.Table, error) {
			return akvorado.Table{}, errors.New("database down")
		}}
		out, ok := call(t, connect(t, api), "explain_spike", args)
		if ok {
			t.Errorf("%v succeeded: %s", args, out)
		}
		wantContains(t, out, want)
	}
}

// With a single exporter, saying it carried the whole increase explains nothing.
func TestExplainSpikeSkipsDimensionsWithOneValue(t *testing.T) {
	api := &fakeAPI{dimensions: []string{"SrcAS", "ExporterName"}, respond: func(q akvorado.TableQuery) (akvorado.Table, error) {
		during := q.End.Equal(now)
		switch {
		case q.Dimensions[0] == "ExporterName" && during:
			return rows(q, "router1", 1000), nil
		case q.Dimensions[0] == "ExporterName":
			return rows(q, "router1", 200), nil
		case during:
			return rows(q, "attacker", 900, "steady", 100), nil
		}
		return rows(q, "attacker", 100, "steady", 100), nil
	}}
	e := explain(t, api, map[string]any{"spike_start": "2026-03-10T11:50:00Z", "spike_end": "2026-03-10T12:00:00Z"})
	if len(e.Findings) != 1 || e.Findings[0].Name != "source_asns" {
		t.Errorf("findings = %+v", e.Findings)
	}
}
