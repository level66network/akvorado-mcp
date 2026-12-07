package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

const (
	searchSpan          = 6 * time.Hour
	defaultContributors = 3
	// A spike stands out from the typical traffic by this factor at least.
	spikeFactor = 1.5
	// Shorter windows hold too few flows to compare.
	minSpike    = 5 * time.Minute
	minBaseline = 30 * time.Minute
	// The baseline right before a spike is this many times as long.
	baselineSpans = 3
)

type spikeInput struct {
	timeInput
	SpikeStart     string `json:"spike_start,omitempty" jsonschema:"start of the spike, RFC 3339; give it with spike_end to skip the search"`
	SpikeEnd       string `json:"spike_end,omitempty" jsonschema:"end of the spike, RFC 3339"`
	BaselineOffset string `json:"baseline_offset,omitempty" jsonschema:"compare with the same window this long before, like 1d or 7d (default: the traffic right before the spike)"`
	Filter         string `json:"filter,omitempty" jsonschema:"Akvorado filter to narrow the search and the explanation, like InIfBoundary = external"`
	Units          string `json:"units,omitempty" jsonschema:"l3bps (default), l2bps, pps or fps; use pps for packet floods"`
	Limit          int    `json:"limit,omitempty" jsonschema:"contributors per finding (default 3)"`
}

type contributor struct {
	Values map[string]string `json:"values"`
	delta
	Share                float64 `json:"share_of_increase_percent"`
	BaselineIsUpperBound bool    `json:"baseline_is_upper_bound,omitempty"`
}

type finding struct {
	Name         string        `json:"name"`
	Contributors []contributor `json:"contributors"`
}

type spikeOutput struct {
	Found    bool    `json:"spike_found"`
	Note     string  `json:"note,omitempty"`
	Spike    *window `json:"spike_range,omitempty"`
	Baseline *window `json:"baseline_range,omitempty"`
	Units    string  `json:"units"`
	Total    *delta  `json:"total,omitempty"`
	// DayEarlier is the traffic of the same window a day before, for a spike
	// that was searched for.
	DayEarlier *int64    `json:"day_earlier_average,omitempty"`
	Findings   []finding `json:"findings"`
	Warnings   []string  `json:"warnings,omitempty"`
}

func (h handlers) explainSpike(ctx context.Context, in spikeInput) (spikeOutput, error) {
	request, err := h.spikeRequest(ctx, in)
	if err != nil {
		return spikeOutput{}, err
	}
	out := spikeOutput{Units: request.query.Units, Findings: []finding{}, Warnings: request.warnings}
	spike, found, err := h.spikeWindow(ctx, in, request.query)
	if err != nil {
		return spikeOutput{}, err
	}
	if !found {
		out.Note = "no spike: the peak is less than 1.5 times the typical traffic in this range. " +
			"Give spike_start and spike_end to examine a window anyway, or narrow the filter."
		return out, nil
	}
	baseline, err := baselineFor(spike, in.BaselineOffset)
	if err != nil {
		return spikeOutput{}, err
	}
	if h.maxRange > 0 && baseline.End.Sub(baseline.Start) > h.maxRange {
		baseline.Start = baseline.End.Add(-h.maxRange)
		out.Warnings = append(out.Warnings,
			fmt.Sprintf("baseline shortened to %s, the longest range this server allows", h.maxRange))
	}
	out.Found, out.Spike, out.Baseline = true, &spike, &baseline
	out, err = h.explain(ctx, request, out)
	if err != nil || in.SpikeStart != "" || !out.Found || out.Total == nil {
		return out, err
	}
	return h.checkDaily(ctx, request, out), nil
}

type spikeRequest struct {
	query    akvorado.Query
	rankings []rankingSpec
	limit    int
	warnings []string
}

func (h handlers) spikeRequest(ctx context.Context, in spikeInput) (spikeRequest, error) {
	var request spikeRequest
	if (in.SpikeStart == "") != (in.SpikeEnd == "") {
		return request, errors.New("give both spike_start and spike_end, or neither")
	}
	times := in.timeInput
	if times == (timeInput{}) {
		times.Last = h.searchRange()
	}
	query, err := queryInput{timeInput: times, Filter: in.Filter, Units: in.Units}.query(h.now(), nil)
	if err != nil {
		return request, err
	}
	configuration, err := h.api.Configuration(ctx)
	if err != nil {
		return request, err
	}
	request = spikeRequest{query: query, limit: in.Limit}
	if request.limit == 0 {
		request.limit = defaultContributors
	}
	// As many rows as allowed, so that few values are missing from one window.
	request.query.Limit = configuration.DimensionsLimit
	request.rankings, request.warnings = available(sectionNames(), configuration.Dimensions)
	return request, nil
}

// searchRange is how far back to look for a spike when no range is given.
func (h handlers) searchRange() string {
	span := searchSpan
	if h.maxRange > 0 {
		span = min(span, h.maxRange)
	}
	return span.String()
}

// spikeWindow returns the window given by the caller, or searches the range.
func (h handlers) spikeWindow(ctx context.Context, in spikeInput, query akvorado.Query) (window, bool, error) {
	if in.SpikeStart != "" {
		start, end, err := timeInput{Start: in.SpikeStart, End: in.SpikeEnd}.resolve(h.now())
		return window{start, end}, err == nil, err
	}
	query.Dimensions, query.Limit = []string{}, defaultLimit
	line, err := h.api.Line(ctx, akvorado.LineQuery{Query: query, Points: summaryPoints})
	if err != nil {
		return window{}, false, err
	}
	if len(line.Rows) == 0 {
		return window{}, false, errors.New("no data in this range")
	}
	spike, found := findSpike(line.Time, line.Points[0])
	return spike, found, nil
}

// findSpike returns the window around the peak in which the traffic stays above
// halfway between the median and the peak. The first and last points are left
// out as their intervals are often incomplete.
func findSpike(times []time.Time, points []int64) (window, bool) {
	last := len(points) - 2
	if last < 3 {
		return window{}, false
	}
	inner := points[1 : last+1]
	sorted := slices.Sorted(slices.Values(inner))
	median, peak := sorted[len(sorted)/2], sorted[len(sorted)-1]
	if peak == 0 || float64(peak) < spikeFactor*float64(median) {
		return window{}, false
	}
	threshold := median + (peak-median)/2
	from := 1 + slices.Index(inner, peak)
	to := from
	for from > 1 && points[from-1] >= threshold {
		from--
	}
	for to < last && points[to+1] >= threshold {
		to++
	}
	spike := window{times[from], times[to+1]}
	if short := minSpike - spike.End.Sub(spike.Start); short > 0 {
		spike = window{spike.Start.Add(-short / 2), spike.End.Add(short / 2)}
	}
	return spike, true
}

func baselineFor(spike window, offset string) (window, error) {
	length := spike.End.Sub(spike.Start)
	if offset == "" {
		before := max(baselineSpans*length, minBaseline)
		return window{spike.Start.Add(-before), spike.Start}, nil
	}
	shift, err := ParseLength(offset)
	if err != nil {
		return window{}, err
	}
	if shift < length {
		return window{}, errors.New("baseline_offset is shorter than the spike: the windows would overlap")
	}
	return window{spike.Start.Add(-shift), spike.End.Add(-shift)}, nil
}
