package guard_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/guard"
	"github.com/level66network/akvorado-mcp/internal/tools"
)

// inner records which calls get through. Unused methods panic.
type inner struct {
	tools.API
	calls []string
	// configurations counts the Configuration calls.
	configurations int
}

func (i *inner) Configuration(context.Context) (akvorado.Configuration, error) {
	i.configurations++
	return akvorado.Configuration{
		Dimensions:  []string{"SrcAS", "SrcAddr", "DstAddr", "ExporterName", "InIfName"},
		Truncatable: []string{"SrcAddr", "DstAddr"},
	}, nil
}

func (i *inner) Exporters(context.Context) ([]string, error) { return []string{"router1"}, nil }

func (i *inner) Averages(context.Context, akvorado.TableQuery) (akvorado.Table, error) {
	i.calls = append(i.calls, "averages")
	return akvorado.Table{}, nil
}

func (i *inner) Line(context.Context, akvorado.LineQuery) (akvorado.Line, error) {
	i.calls = append(i.calls, "line")
	return akvorado.Line{}, nil
}

// Reverse swaps Src and Dst, like the console.
func (i *inner) Reverse(_ context.Context, dimensions []string, filter string) (akvorado.Reversed, error) {
	swap := strings.NewReplacer("Src", "Dst", "Dst", "Src")
	out := akvorado.Reversed{Filter: swap.Replace(filter)}
	for _, d := range dimensions {
		out.Dimensions = append(out.Dimensions, swap.Replace(d))
	}
	return out, nil
}

func (i *inner) ValidateFilter(context.Context, string) (akvorado.FilterValidation, error) {
	i.calls = append(i.calls, "validate")
	return akvorado.FilterValidation{Message: "ok"}, nil
}

func (i *inner) CompleteFilter(_ context.Context, q akvorado.CompleteQuery) ([]akvorado.Completion, error) {
	i.calls = append(i.calls, "complete")
	return []akvorado.Completion{{Label: "SrcAS"}, {Label: "SrcAddr"}}, nil
}

var (
	ctx   = context.Background()
	start = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
)

func query(span time.Duration, filter string, dimensions ...string) akvorado.Query {
	return akvorado.Query{Start: start, End: start.Add(span), Filter: filter, Dimensions: dimensions}
}

func TestHiddenDimensionsAreRefused(t *testing.T) {
	in := &inner{}
	api := guard.New(in, guard.Limits{Hidden: []string{"srcaddr"}})
	refused := map[string]error{}
	_, refused["dimension"] = api.Averages(ctx, akvorado.TableQuery{Query: query(time.Hour, "", "SrcAddr")})
	_, refused["filter"] = api.Averages(ctx, akvorado.TableQuery{Query: query(time.Hour, "SRCADDR << 192.0.2.0/24", "SrcAS")})
	_, refused["line"] = api.Line(ctx, akvorado.LineQuery{Query: query(time.Hour, "(SrcAddr=192.0.2.1)")})
	// The other direction of DstAddr is SrcAddr.
	_, refused["mirrored line"] = api.Line(ctx, akvorado.LineQuery{Query: query(time.Hour, "", "DstAddr"), Bidirectional: true})
	_, refused["mirrored averages"] = api.Averages(ctx, akvorado.TableQuery{Query: query(time.Hour, "DstAddr = 192.0.2.1"), Bidirectional: true})
	_, refused["reverse"] = api.Reverse(ctx, []string{"DstAddr"}, "")
	_, refused["validate"] = api.ValidateFilter(ctx, "SrcAddr = 192.0.2.1")
	_, refused["complete"] = api.CompleteFilter(ctx, akvorado.CompleteQuery{What: "value", Column: "srcAddr"})
	for name, err := range refused {
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "srcaddr is hidden") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(in.calls) != 0 {
		t.Errorf("calls got through: %v", in.calls)
	}
}

func TestHiddenDimensionsAreNotListed(t *testing.T) {
	api := guard.New(&inner{}, guard.Limits{Hidden: []string{"SrcAddr", "ExporterName"}})
	configuration, err := api.Configuration(ctx)
	if err != nil || !slices.Equal(configuration.Dimensions, []string{"SrcAS", "DstAddr", "InIfName"}) ||
		!slices.Equal(configuration.Truncatable, []string{"DstAddr"}) {
		t.Errorf("configuration = %+v, %v", configuration, err)
	}
	if exporters, err := api.Exporters(ctx); err != nil || len(exporters) != 0 {
		t.Errorf("exporters = %v, %v", exporters, err)
	}
	columns, err := api.CompleteFilter(ctx, akvorado.CompleteQuery{What: "column"})
	if err != nil || len(columns) != 1 || columns[0].Label != "SrcAS" {
		t.Errorf("columns = %v, %v", columns, err)
	}
}

func TestOtherQueriesPass(t *testing.T) {
	in := &inner{}
	api := guard.New(in, guard.Limits{Hidden: []string{"SrcAddr"}, MaxRange: 24 * time.Hour})
	if _, err := api.Averages(ctx, akvorado.TableQuery{Query: query(24*time.Hour, "SrcAS = AS64500", "SrcAS")}); err != nil {
		t.Error(err)
	}
	if _, err := api.Line(ctx, akvorado.LineQuery{Query: query(time.Hour, "", "SrcAS"), Bidirectional: true}); err != nil {
		t.Error(err)
	}
	if exporters, _ := api.Exporters(ctx); len(exporters) != 1 {
		t.Error("exporters withheld")
	}
}

func TestRangeIsCapped(t *testing.T) {
	in := &inner{}
	api := guard.New(in, guard.Limits{MaxRange: 24 * time.Hour})
	_, averagesErr := api.Averages(ctx, akvorado.TableQuery{Query: query(25*time.Hour, "")})
	_, lineErr := api.Line(ctx, akvorado.LineQuery{Query: query(48*time.Hour, "")})
	for _, err := range []error{averagesErr, lineErr} {
		if err == nil || !strings.Contains(err.Error(), "24h") {
			t.Errorf("error = %v", err)
		}
	}
	if len(in.calls) != 0 {
		t.Errorf("calls got through: %v", in.calls)
	}
}

// A mistyped name must not silently expose a column.
func TestUnknownHiddenDimensionStopsQueries(t *testing.T) {
	in := &inner{}
	api := guard.New(in, guard.Limits{Hidden: []string{"SrcAdr"}})
	_, err := api.Averages(ctx, akvorado.TableQuery{Query: query(time.Hour, "", "SrcAS")})
	if err == nil || !strings.Contains(err.Error(), "SrcAdr") || len(in.calls) != 0 {
		t.Errorf("error = %v, calls = %v", err, in.calls)
	}
}

func TestHiddenNamesCheckIsCached(t *testing.T) {
	in := &inner{}
	api := guard.New(in, guard.Limits{Hidden: []string{"SrcAddr"}})
	for range 3 {
		if _, err := api.Averages(ctx, akvorado.TableQuery{Query: query(time.Hour, "", "SrcAS")}); err != nil {
			t.Fatal(err)
		}
	}
	if in.configurations != 1 {
		t.Errorf("configuration fetched %d times", in.configurations)
	}
}
