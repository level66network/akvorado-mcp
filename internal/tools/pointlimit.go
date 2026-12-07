package tools

import (
	"fmt"
	"slices"
)

// maxPointValues bounds the data points of one answer, over all series, to keep
// it at some tens of kilobytes.
const maxPointValues = 2000

// limitPoints leaves the data points out of an answer that has too many, and
// says so. The summaries stay. It does not modify the original.
func limitPoints(out seriesOutput) seriesOutput {
	count, intervals := len(out.Series), len(out.Times)
	if count*intervals <= maxPointValues {
		return out
	}
	summaries := slices.Clone(out.Series)
	for i := range summaries {
		summaries[i].Points = nil
	}
	warning := fmt.Sprintf("data points left out: %d series of %d intervals are more than %d values. "+
		"To get them, ask for fewer points, a lower limit, fewer dimensions, or leave out both_directions and compare_previous.",
		count, intervals, maxPointValues)
	out.Series, out.Times = summaries, nil
	out.Warnings = append(slices.Clip(out.Warnings), warning)
	return out
}
