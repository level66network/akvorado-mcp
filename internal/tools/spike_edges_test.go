package tools_test

import (
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/tools"
)

var givenSpike = map[string]any{
	"spike_start": "2026-03-10T11:50:00Z", "spike_end": "2026-03-10T12:00:00Z",
	"filter": "DstAddr = 192.0.2.7",
}

// quietBefore has filtered traffic during the spike only. Whether the instance
// holds any older data is up to the caller.
func quietBefore(retained bool) func(akvorado.TableQuery) (akvorado.Table, error) {
	return func(q akvorado.TableQuery) (akvorado.Table, error) {
		switch {
		case q.End.Equal(now):
			return rows(q, "attacker", 900), nil
		case q.Filter == "" && retained:
			return rows(q, "unrelated", 5), nil
		}
		return akvorado.Table{}, nil
	}
}

func TestExplainSpikeExplainsNewTraffic(t *testing.T) {
	api := &fakeAPI{dimensions: []string{"SrcAS"}, respond: quietBefore(true)}
	e := explain(t, api, givenSpike)
	// The data must reach back to the start of the baseline, not merely into it.
	for _, q := range api.asked {
		if q.Filter == "" && (!q.Start.Equal(e.Baseline.Start) || q.End.Sub(q.Start) != 5*time.Minute) {
			t.Errorf("probed %s to %s", q.Start, q.End)
		}
	}
	if !e.Found || e.Note == "" || e.Total == nil || e.Total.Change != 900 || e.Total.Baseline != 0 {
		t.Fatalf("explanation = %+v", e)
	}
	if len(e.Findings) != 1 || e.Findings[0].Contributors[0].Values["SrcAS"] != "attacker" {
		t.Errorf("findings = %+v", e.Findings)
	}
}

func TestExplainSpikeDoesNotCallExpiredDataNew(t *testing.T) {
	e := explain(t, &fakeAPI{dimensions: []string{"SrcAS"}, respond: quietBefore(false)}, givenSpike)
	if e.Total != nil || len(e.Findings) != 0 || len(e.Warnings) == 0 {
		t.Errorf("explanation = %+v", e)
	}
}

func TestExplainSpikeStaysWithinTheRangeCap(t *testing.T) {
	line := timeline(10, 200, 210, 190, 200, 205, 195, 900, 1000, 880, 200, 50)
	api := &fakeAPI{dimensions: []string{"SrcAS"}, lineResult: &line, respond: spikeTraffic}
	session := connectWith(t, api, tools.Options{Now: clock, MaxRange: 30 * time.Minute})
	out, ok := call(t, session, "explain_spike", nil)
	if !ok {
		t.Fatal(out)
	}
	if span := api.line.End.Sub(api.line.Start); span != 30*time.Minute {
		t.Errorf("searched %s", span)
	}
	for _, q := range api.asked {
		if span := q.End.Sub(q.Start); span > 30*time.Minute {
			t.Errorf("queried %s", span)
		}
	}
	wantContains(t, out, "baseline shortened")
}
