package akvorado

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

const (
	// tablePoints keeps queries cheap: it makes Akvorado pick consolidated data.
	tablePoints = 20
	// percentPoints is used for utilisation, which has no total. Averaging its
	// intervals is only accurate when there are many of them.
	percentPoints = 200
	// Other names the values outside the top rows.
	Other = "Other"
)

// Averages returns the average rate of the top dimension combinations over the
// whole requested range.
//
// It is derived from the line graph. The console's table view (graph/sankey)
// divides by the time span between the first and last matching flow, which
// overstates sporadic traffic, sometimes many times over.
func (c *Client) Averages(ctx context.Context, query TableQuery) (Table, error) {
	percent := strings.HasSuffix(query.Units, "%")
	input := LineQuery{Query: query.Query, Points: tablePoints, Bidirectional: query.Bidirectional}
	if percent {
		input.Points = percentPoints
	}
	var line struct {
		Rows    [][]string `json:"rows"`
		Axis    []int      `json:"axis"`
		Average []int64    `json:"average"`
		Total   []int64    `json:"total"`
	}
	if err := c.do(ctx, http.MethodPost, "graph/line", input, &line); err != nil {
		return Table{}, err
	}
	values := line.Total
	if percent {
		values = line.Average
	}
	if len(values) != len(line.Rows) || len(line.Axis) != len(line.Rows) {
		return Table{}, fmt.Errorf("akvorado graph/line: inconsistent result")
	}
	seconds := int64(query.End.Sub(query.Start).Seconds())
	table := Table{Rows: [][]string{}, Xps: []int64{}, Axis: []int{}}
	for i, row := range line.Rows {
		rate := values[i]
		if !percent {
			rate /= max(seconds, 1)
		}
		if rate == 0 && IsOther(row) {
			continue
		}
		table.Rows = append(table.Rows, row)
		table.Xps = append(table.Xps, rate)
		table.Axis = append(table.Axis, line.Axis[i])
	}
	return table, nil
}

// IsOther tells whether the values are those of the row folding everything
// outside the top rows: Akvorado sets all of them to Other.
func IsOther(values []string) bool {
	return len(values) > 0 && !slices.ContainsFunc(values, func(value string) bool { return value != Other })
}
