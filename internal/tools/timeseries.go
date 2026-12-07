package tools

import (
	"context"
	"slices"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

const (
	defaultPoints = 60
	minPoints     = 5
	maxPoints     = 500
)

// Akvorado numbers the series: 1 is the requested range, 2 its reverse, 3 and 4
// the same for the previous period.
const (
	reverseAxis            = 2
	previousPeriodAxis     = 3
	previousPeriodBackAxis = 4
)

type seriesInput struct {
	Dimensions []string `json:"dimensions,omitempty" jsonschema:"columns to split the traffic by; leave empty for the total"`
	queryInput
	rankInput
	Points          int  `json:"points,omitempty" jsonschema:"approximate number of intervals, 5 to 500 (default 60)"`
	ComparePrevious bool `json:"compare_previous,omitempty" jsonschema:"also return the total of the preceding hour, day, week, 4 weeks or year, depending on the range length; its times are shifted onto the requested range"`
	IncludePoints   bool `json:"include_points,omitempty" jsonschema:"also return the data points; they are left out when series times intervals exceeds 2000"`
	BothDirections  bool `json:"both_directions,omitempty" jsonschema:"also return the opposite direction, with source and destination swapped: with InIfBoundary = external, forward is inbound and reverse is outbound"`
}

type summary struct {
	Average string `json:"average"`
	Max     string `json:"max"`
	P95     string `json:"p95"`
}

type series struct {
	Direction      string            `json:"direction,omitempty"`
	Values         map[string]string `json:"values"`
	PreviousPeriod bool              `json:"previous_period,omitempty"`
	Average        int64             `json:"average"`
	Min            int64             `json:"min"`
	Max            int64             `json:"max"`
	Last           int64             `json:"last"`
	P95            int64             `json:"p95"`
	PeakAt         time.Time         `json:"peak_at"`
	Readable       summary           `json:"readable"`
	Points         []int64           `json:"points,omitempty"`
}

type seriesOutput struct {
	Start           time.Time   `json:"start"`
	End             time.Time   `json:"end"`
	Units           string      `json:"units"`
	ReverseFilter   string      `json:"reverse_filter,omitempty"`
	IntervalSeconds int         `json:"interval_seconds"`
	Times           []time.Time `json:"times,omitempty"`
	Series          []series    `json:"series"`
	PreviousPeriod  *period     `json:"previous_period,omitempty"`
	Warnings        []string    `json:"warnings,omitempty"`
}

func (h handlers) trafficOverTime(ctx context.Context, in seriesInput) (seriesOutput, error) {
	out, err := h.timeSeries(ctx, in)
	if err != nil {
		return seriesOutput{}, err
	}
	return limitPoints(out), nil
}

// timeSeries answers with every data point asked for, however many.
func (h handlers) timeSeries(ctx context.Context, in seriesInput) (seriesOutput, error) {
	query, err := in.query(h.now(), in.Dimensions)
	if err != nil {
		return seriesOutput{}, err
	}
	query = in.rankInput.apply(query)
	reversed, err := h.reverse(ctx, query, in.BothDirections)
	if err != nil {
		return seriesOutput{}, err
	}
	line, err := h.api.Line(ctx, akvorado.LineQuery{
		Query: query, Points: in.Points,
		Bidirectional: in.BothDirections, PreviousPeriod: in.ComparePrevious,
	})
	if err != nil {
		return seriesOutput{}, err
	}
	out := seriesOutput{
		Start: query.Start, End: query.End, Units: query.Units,
		ReverseFilter: reversed.Filter,
	}
	if in.ComparePrevious {
		out.PreviousPeriod, out.Warnings = previousPeriod(query.Start, query.End)
	}
	if len(line.Time) > 1 {
		out.IntervalSeconds = int(line.Time[1].Sub(line.Time[0]).Seconds())
	}
	if in.IncludePoints {
		out.Times = line.Time
	}
	out.Series = allSeries(line, query, reversed, in.IncludePoints)
	return out, nil
}

// allSeries summarises every row, naming the reversed ones accordingly.
func allSeries(line akvorado.Line, query akvorado.Query, reversed akvorado.Reversed, withPoints bool) []series {
	out := []series{}
	for i := range line.Rows {
		dimensions := query.Dimensions
		if line.Axis[i] == reverseAxis {
			dimensions = reversed.Dimensions
		}
		s := summarise(line, i, dimensions, query.Units)
		if withPoints {
			s.Points = line.Points[i]
		}
		out = append(out, s)
	}
	return out
}

func summarise(line akvorado.Line, row int, dimensions []string, units string) series {
	points := line.Points[row]
	average, minimum, p95 := line.Average[row], line.Min[row], line.P95[row]
	if len(points) >= trimFrom {
		average, minimum, p95 = completeStatistics(points[1 : len(points)-1])
	}
	s := series{
		Values:  label(dimensions, line.Rows[row]),
		Average: average,
		Min:     minimum,
		Max:     line.Max[row],
		Last:    line.Last[row],
		P95:     p95,
		PeakAt:  line.Time[slices.Index(points, slices.Max(points))],
		Readable: summary{
			Average: readable(average, units),
			Max:     readable(line.Max[row], units),
			P95:     readable(p95, units),
		},
	}
	axis := line.Axis[row]
	if axis == reverseAxis || axis == previousPeriodBackAxis {
		s.Direction = reverseDirection
	}
	// The previous period is a total: its rows carry no dimension values.
	if axis == previousPeriodAxis || axis == previousPeriodBackAxis {
		s.Values, s.PreviousPeriod = map[string]string{}, true
	}
	return s
}
