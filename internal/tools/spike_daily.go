package tools

import (
	"context"
	"fmt"
)

const dailyNote = "traffic was at a similar level at the same time a day earlier, so this looks like " +
	"the daily pattern: compare with baseline_offset 1d to see what differs from it"

// checkDaily adds what the same window carried a day earlier. A search over
// hours finds the busiest time of the day as readily as an unusual event.
func (h handlers) checkDaily(ctx context.Context, request spikeRequest, out spikeOutput) spikeOutput {
	if len(request.rankings) == 0 || out.Spike.End.Sub(out.Spike.Start) >= day {
		return out
	}
	query := request.query
	query.Dimensions = request.rankings[0].dimensions
	query.Start, query.End = out.Spike.Start.Add(-day), out.Spike.End.Add(-day)
	earlier, err := h.ranking(ctx, query)
	if err != nil {
		out.Warnings = append(out.Warnings, fmt.Sprintf("could not look at the day before: %v", err))
		return out
	}
	// Nothing there can mean no traffic or no data any more.
	if earlier.total == 0 {
		return out
	}
	out.DayEarlier = &earlier.total
	// The same measure that makes a peak a spike.
	if float64(out.Total.Current) < spikeFactor*float64(earlier.total) {
		out.Warnings = append(out.Warnings, dailyNote)
	}
	return out
}
