package tools_test

import (
	"testing"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

// byDimension answers with the given rows during the spike and before it.
func byDimension(during, before map[string]map[string]int64) func(akvorado.TableQuery) (akvorado.Table, error) {
	return func(q akvorado.TableQuery) (akvorado.Table, error) {
		source := before
		if q.End.Equal(now) {
			source = during
		}
		pairs := []any{}
		for value, rate := range source[q.Dimensions[0]] {
			pairs = append(pairs, value, int(rate))
		}
		return rows(q, pairs...), nil
	}
}

var lastTenMinutes = map[string]any{"spike_start": "2026-03-10T11:50:00Z", "spike_end": "2026-03-10T12:00:00Z"}

// A value can grow by more than the total does when others drop.
func TestSpikeSharesNeverExceedTheWhole(t *testing.T) {
	api := &fakeAPI{dimensions: []string{"SrcAS"}, respond: byDimension(
		map[string]map[string]int64{"SrcAS": {"attacker": 900, "fading": 0}},
		map[string]map[string]int64{"SrcAS": {"attacker": 0, "fading": 100}},
	)}
	e := explain(t, api, lastTenMinutes)
	if e.Total.Change != 800 || e.Findings[0].Contributors[0].Share != 100 {
		t.Errorf("explanation = %+v", e)
	}
}

// Rankings can be answered from different tables, whose totals differ a little.
func TestSpikeSharesUseTheTotalOfTheirOwnRanking(t *testing.T) {
	api := &fakeAPI{dimensions: []string{"SrcAS", "DstAS"}, respond: byDimension(
		map[string]map[string]int64{"SrcAS": {"a": 900, "b": 100}, "DstAS": {"c": 400, "d": 100}},
		map[string]map[string]int64{"SrcAS": {"a": 100, "b": 100}, "DstAS": {"c": 100, "d": 0}},
	)}
	e := explain(t, api, lastTenMinutes)
	if len(e.Findings) != 2 || e.Findings[1].Contributors[0].Share != 75 {
		t.Errorf("findings = %+v", e.Findings)
	}
}
