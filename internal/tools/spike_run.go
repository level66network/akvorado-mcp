package tools

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

type comparison struct {
	name        string
	dimensions  []string
	now, before ranked
	// isNew marks traffic that matched the filter only during the spike.
	isNew bool
	err   error
}

const (
	newTrafficNote = "nothing matched the filter in the baseline: all of this traffic is new"
	nothingNote    = "nothing could be compared, so it is unknown whether this is a spike: see the warnings"
	// rawColumn can only be answered from unaggregated flows, which are kept
	// the shortest.
	rawColumn = "SrcPort"
)

// explain fills in what makes up the difference between the two windows.
func (h handlers) explain(ctx context.Context, request spikeRequest, out spikeOutput) (spikeOutput, error) {
	results := inParallel(request.rankings,
		func(spec rankingSpec) comparison {
			return h.compareWindows(ctx, request, spec, *out.Spike, *out.Baseline)
		},
		func(spec rankingSpec, err error) comparison { return comparison{name: spec.name, err: err} })
	var lastError error
	incomplete := []comparison{}
	for _, result := range results {
		switch {
		case result.err != nil:
			lastError = result.err
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s failed: %v", result.name, result.err))
		case result.now.total == 0 || (result.before.total == 0 && !result.isNew):
			incomplete = append(incomplete, result)
		default:
			out = addComparison(out, result, request.limit)
		}
	}
	out.Warnings = append(out.Warnings, emptyWarnings(incomplete)...)
	switch {
	case out.Total == nil && lastError != nil:
		return spikeOutput{}, fmt.Errorf("nothing could be compared: %w", lastError)
	case out.Total == nil:
		out.Found, out.Note = false, nothingNote
	case out.Total.Change <= 0:
		out.Found, out.Findings = false, []finding{}
		out.Note = "traffic in this window is not higher than in the baseline"
	}
	return out, nil
}

// addComparison adds what one comparison found. The first one gives the totals.
func addComparison(out spikeOutput, result comparison, limit int) spikeOutput {
	if out.Total == nil {
		total := newDelta(result.now.total, result.before.total, out.Units)
		out.Total = &total
	}
	// A dimension with a single value cannot tell where traffic came from.
	if result.isNew {
		out.Note = newTrafficNote
	} else if singleValue(result) {
		return out
	}
	if found := contributors(result, limit, out.Units); len(found) > 0 {
		out.Findings = append(out.Findings, finding{Name: result.name, Contributors: found})
	}
	return out
}

// emptyWarnings says once for each empty window which comparisons lack it.
func emptyWarnings(results []comparison) []string {
	names := map[string][]string{}
	for _, result := range results {
		for _, reason := range emptyWindows(result.now, result.before) {
			names[reason] = append(names[reason], result.name)
		}
	}
	warnings := []string{}
	for _, reason := range slices.Sorted(maps.Keys(names)) {
		warnings = append(warnings, strings.Join(names[reason], ", ")+": "+reason)
	}
	return warnings
}

func (h handlers) compareWindows(ctx context.Context, request spikeRequest, spec rankingSpec, spike, baseline window) comparison {
	result := comparison{name: spec.name, dimensions: spec.dimensions}
	query := request.query
	query.Dimensions = spec.dimensions
	query.Start, query.End = spike.Start, spike.End
	if result.now, result.err = h.ranking(ctx, query); result.err != nil {
		return result
	}
	query.Start, query.End = baseline.Start, baseline.End
	result.before, result.err = h.ranking(ctx, query)
	if result.err == nil && result.before.total == 0 && result.now.total > 0 && query.Filter != "" {
		result.isNew = h.holdsData(ctx, query)
	}
	return result
}

// holdsData tells whether even the shortest-lived flows reach back to the
// window. Only then does an empty filtered answer mean there was no traffic,
// rather than that the data has expired. In doubt it answers no.
func (h handlers) holdsData(ctx context.Context, query akvorado.Query) bool {
	query.Dimensions, query.Filter = []string{rawColumn}, ""
	// Only the start of the window: flows later in it would not prove that
	// all of it is still there.
	if earliest := query.Start.Add(minSpike); earliest.Before(query.End) {
		query.End = earliest
	}
	anything, err := h.ranking(ctx, query)
	return err == nil && anything.total > 0
}

// singleValue tells whether one value carries all traffic in both windows.
func singleValue(result comparison) bool {
	values := map[string]bool{}
	for _, w := range []ranked{result.now, result.before} {
		if w.missing > 0 {
			return false
		}
		for key := range w.rows {
			values[key] = true
		}
	}
	return len(values) == 1
}

// contributors lists the values that grew the most. Their share is of what
// grew in this dimension: its net increase, or the sum of all listed increases
// where other values dropped. Rankings can come from different tables, so each
// is measured against itself.
func contributors(result comparison, limit int, units string) []contributor {
	grown := []changeRow{}
	sum := int64(0)
	for _, change := range diff(result.dimensions, result.now, result.before, units) {
		if change.Change > 0 {
			grown = append(grown, change)
			sum += change.Change
		}
	}
	whole := max(sum, result.now.total-result.before.total)
	out := []contributor{}
	for _, change := range grown[:min(limit, len(grown))] {
		out = append(out, contributor{
			Values: change.Values, delta: change.delta,
			Share:                percent(change.Change, whole),
			BaselineIsUpperBound: change.BaselineIsUpperBound,
		})
	}
	return out
}
