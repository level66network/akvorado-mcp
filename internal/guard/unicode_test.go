package guard_test

import (
	"testing"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/guard"
)

// Akvorado lowercases names before matching them, so İ (U+0130) reads as i.
func TestHiddenDimensionsCannotBeSpelledWithLookAlikes(t *testing.T) {
	in := &inner{}
	api := guard.New(in, guard.Limits{Hidden: []string{"DstAddr"}})
	_, completion := api.CompleteFilter(ctx, akvorado.CompleteQuery{What: "value", Column: "Dstİddr"})
	_, odd := api.CompleteFilter(ctx, akvorado.CompleteQuery{What: "value", Column: "Dst Addr"})
	api = guard.New(in, guard.Limits{Hidden: []string{"InIfName"}})
	_, filtered := api.ValidateFilter(ctx, "İnIfName = \"x\"")
	_, grouped := api.Averages(ctx, akvorado.TableQuery{Query: query(0, "", "İnIfName")})
	for name, err := range map[string]error{"completion": completion, "odd": odd, "filter": filtered, "dimension": grouped} {
		if err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
