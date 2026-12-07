package tools

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

type compareInput struct {
	Dimensions []string `json:"dimensions" jsonschema:"columns to group by, like SrcAS or DstAddr; fewer dimensions give sharper results; for totals use traffic_over_time"`
	queryInput
	BaselineOffset string `json:"baseline_offset,omitempty" jsonschema:"how far before the range the baseline starts, like 1d or 7d (default: the length of the range, so the window right before it)"`
}

type window struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type delta struct {
	Current        int64  `json:"current"`
	Baseline       int64  `json:"baseline"`
	Change         int64  `json:"change"`
	ReadableChange string `json:"readable_change"`
}

type changeRow struct {
	Values map[string]string `json:"values"`
	delta
	CurrentIsUpperBound  bool `json:"current_is_upper_bound,omitempty"`
	BaselineIsUpperBound bool `json:"baseline_is_upper_bound,omitempty"`
}

type compareOutput struct {
	Range    window      `json:"range"`
	Baseline window      `json:"baseline_range"`
	Units    string      `json:"units"`
	Total    delta       `json:"total"`
	Changes  []changeRow `json:"changes"`
	Warnings []string    `json:"warnings,omitempty"`
}

func (h handlers) compareTraffic(ctx context.Context, in compareInput) (compareOutput, error) {
	current, baseline, err := h.compareQueries(ctx, in)
	if err != nil {
		return compareOutput{}, err
	}
	now, err := h.ranking(ctx, current)
	if err != nil {
		return compareOutput{}, err
	}
	before, err := h.ranking(ctx, baseline)
	if err != nil {
		return compareOutput{}, err
	}
	shown := in.Limit
	if shown == 0 {
		shown = defaultLimit
	}
	changes := diff(current.Dimensions, now, before, current.Units)
	return compareOutput{
		Range:    window{current.Start, current.End},
		Baseline: window{baseline.Start, baseline.End},
		Units:    current.Units,
		Total:    newDelta(now.total, before.total, current.Units),
		Changes:  changes[:min(shown, len(changes))],
		Warnings: emptyWindows(now, before),
	}, nil
}

func (h handlers) compareQueries(ctx context.Context, in compareInput) (current, baseline akvorado.Query, err error) {
	if current, err = in.query(h.now(), in.Dimensions); err != nil {
		return current, baseline, err
	}
	length := current.End.Sub(current.Start)
	offset := length
	if in.BaselineOffset != "" {
		if offset, err = ParseLength(in.BaselineOffset); err != nil {
			return current, baseline, err
		}
	}
	if offset < length {
		return current, baseline, errors.New("baseline_offset is shorter than the range: the windows would overlap")
	}
	configuration, err := h.api.Configuration(ctx)
	if err != nil {
		return current, baseline, err
	}
	// As many rows as allowed, so that few values are missing from one window.
	current.Limit = configuration.DimensionsLimit
	baseline = current
	baseline.Start, baseline.End = current.Start.Add(-offset), current.End.Add(-offset)
	return current, baseline, nil
}

// ranked is the traffic of one window.
type ranked struct {
	rows  map[string]int64
	total int64
	// missing is the most a value absent from rows can have carried.
	missing int64
}

func (h handlers) ranking(ctx context.Context, query akvorado.Query) (ranked, error) {
	result, err := h.api.Averages(ctx, akvorado.TableQuery{Query: query})
	if err != nil {
		return ranked{}, err
	}
	out := ranked{rows: map[string]int64{}}
	var folded int64
	values := []int64{}
	for i, row := range result.Rows {
		out.total += result.Xps[i]
		if akvorado.IsOther(row) {
			folded += result.Xps[i]
			continue
		}
		out.rows[strings.Join(row, rowSeparator)] = result.Xps[i]
		values = append(values, result.Xps[i])
	}
	// Without an Other row the list is complete: absent means no traffic. With
	// one, an absent value is part of it and ranks below the last top row.
	if folded > 0 {
		out.missing = folded
		if len(values) > 0 && query.Limit > 0 {
			slices.SortFunc(values, func(a, b int64) int { return cmp.Compare(b, a) })
			out.missing = min(folded, values[min(query.Limit, len(values))-1])
		}
	}
	return out, nil
}

// rowSeparator joins dimension values into a map key. It cannot appear in them.
const rowSeparator = "\x00"

// diff returns the changes between two windows, the largest first.
func diff(dimensions []string, now, before ranked, units string) []changeRow {
	keys := map[string]bool{}
	for key := range now.rows {
		keys[key] = true
	}
	for key := range before.rows {
		keys[key] = true
	}
	changes := []changeRow{}
	// In order of their values, which decides between changes of the same size.
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		current, inNow := now.rows[key]
		baseline, inBefore := before.rows[key]
		if !inNow {
			current = now.missing
		}
		if !inBefore {
			baseline = before.missing
		}
		row := changeRow{
			Values:               label(dimensions, strings.Split(key, rowSeparator)),
			delta:                newDelta(current, baseline, units),
			CurrentIsUpperBound:  !inNow && now.missing > 0,
			BaselineIsUpperBound: !inBefore && before.missing > 0,
		}
		// With a bound on one side, the change is only proven in one direction.
		unproven := (row.CurrentIsUpperBound && row.Change >= 0) ||
			(row.BaselineIsUpperBound && row.Change <= 0)
		if row.Change != 0 && !unproven {
			changes = append(changes, row)
		}
	}
	slices.SortStableFunc(changes, func(a, b changeRow) int {
		return cmp.Or(
			cmp.Compare(abs(b.Change), abs(a.Change)),
			cmp.Compare(b.Change, a.Change),
		)
	})
	return changes
}

func newDelta(current, baseline int64, units string) delta {
	change := current - baseline
	return delta{Current: current, Baseline: baseline, Change: change, ReadableChange: signed(change, units)}
}

func abs(value int64) int64 { return max(value, -value) }

func emptyWindows(now, before ranked) []string {
	warnings := []string{}
	for name, w := range map[string]ranked{"requested": now, "baseline": before} {
		if w.total == 0 {
			warnings = append(warnings, "the "+name+" window returned no data: it may be older than the retention, which is shortest for addresses and ports")
		}
	}
	slices.Sort(warnings)
	return warnings
}
