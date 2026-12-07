package tools

import (
	"context"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

type topInput struct {
	Dimensions []string `json:"dimensions" jsonschema:"columns to group by, like SrcAS or DstAddr (see describe_schema); for totals use traffic_over_time"`
	queryInput
	rankInput
	BothDirections bool `json:"both_directions,omitempty" jsonschema:"also rank the opposite direction, with source and destination swapped: with InIfBoundary = external, forward is inbound and reverse is outbound"`
}

type topRow struct {
	Direction string            `json:"direction,omitempty"`
	Values    map[string]string `json:"values"`
	Average   int64             `json:"average"`
	Readable  string            `json:"readable"`
}

type topOutput struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Units string    `json:"units"`
	// ReverseFilter is the filter applied to the reverse rows.
	ReverseFilter string   `json:"reverse_filter,omitempty"`
	Rows          []topRow `json:"rows"`
}

func (h handlers) topTraffic(ctx context.Context, in topInput) (topOutput, error) {
	query, err := in.query(h.now(), in.Dimensions)
	if err != nil {
		return topOutput{}, err
	}
	query = in.rankInput.apply(query)
	reversed, err := h.reverse(ctx, query, in.BothDirections)
	if err != nil {
		return topOutput{}, err
	}
	result, err := h.api.Averages(ctx, akvorado.TableQuery{Query: query, Bidirectional: in.BothDirections})
	if err != nil {
		return topOutput{}, err
	}
	out := topOutput{
		Start: query.Start, End: query.End, Units: query.Units,
		ReverseFilter: reversed.Filter, Rows: []topRow{},
	}
	for i, values := range result.Rows {
		row := topRow{Average: result.Xps[i], Readable: readable(result.Xps[i], query.Units)}
		dimensions := query.Dimensions
		if result.Axis[i] == reverseAxis {
			row.Direction, dimensions = reverseDirection, reversed.Dimensions
		}
		row.Values = label(dimensions, values)
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}
