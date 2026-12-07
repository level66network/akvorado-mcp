package tools

import (
	"math"
	"slices"
)

// Series long enough are judged without their first and last interval, which
// are often incomplete.
const trimFrom = 5

// completeStatistics returns the average, minimum and 95th percentile of the
// intervals, interpolating the percentile like the console does. Unlike the
// console, a quiet interval counts as the minimum.
func completeStatistics(points []int64) (average, minimum, p95 int64) {
	sorted := slices.Sorted(slices.Values(points))
	sum := int64(0)
	for _, value := range sorted {
		sum += value
	}
	position := 0.95 * float64(len(sorted)-1)
	below := int(position)
	above := min(below+1, len(sorted)-1)
	p95 = sorted[below] + int64(math.Round((position-float64(below))*float64(sorted[above]-sorted[below])))
	return sum / int64(len(sorted)), sorted[0], p95
}
