package tools

import (
	"fmt"
	"time"
)

// period is the earlier range a series is compared with.
type period struct {
	window
	ShiftedBy string `json:"shifted_by"`
}

// previousPeriod mirrors how the console chooses the previous period of a graph:
// the shift depends on the length of the range, which can exceed it.
func previousPeriod(start, end time.Time) (*period, []string) {
	length := end.Sub(start)
	name, shift := "one year", start.Sub(start.AddDate(-1, 0, 0))
	for _, step := range []struct {
		below, shift time.Duration
		name         string
	}{
		{2 * time.Hour, time.Hour, "one hour"},
		{2 * day, day, "one day"},
		{14 * day, 7 * day, "one week"},
		{56 * day, 28 * day, "4 weeks"},
	} {
		if length < step.below {
			name, shift = step.name, step.shift
			break
		}
	}
	previous := &period{window{start.Add(-shift), end.Add(-shift)}, name}
	if length <= shift {
		return previous, nil
	}
	return previous, []string{fmt.Sprintf(
		"the previous period overlaps the requested range, as Akvorado shifts it by %s only: "+
			"use compare_traffic for two separate windows", name)}
}
