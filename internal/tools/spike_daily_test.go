package tools_test

import (
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

// dailyTraffic answers spikeTraffic, except for the same time a day earlier.
func dailyTraffic(earlier int) func(akvorado.TableQuery) (akvorado.Table, error) {
	return func(q akvorado.TableQuery) (akvorado.Table, error) {
		if q.End.Before(now.Add(-23 * time.Hour)) {
			return rows(q, "attacker", earlier), nil
		}
		return spikeTraffic(q)
	}
}

func TestExplainSpikeTellsADailyPeak(t *testing.T) {
	for earlier, daily := range map[int]bool{950: true, 100: false} {
		line := timeline(10, 200, 210, 190, 200, 205, 195, 900, 1000, 880, 200, 50)
		api := &fakeAPI{dimensions: []string{"SrcAS"}, lineResult: &line, respond: dailyTraffic(earlier)}
		out, ok := call(t, connect(t, api), "explain_spike", nil)
		if !ok {
			t.Fatal(out)
		}
		wantContains(t, out, `"day_earlier_average":`)
		if strings.Contains(out, "daily pattern") != daily {
			t.Errorf("%d a day earlier: %s", earlier, out)
		}
	}
}
