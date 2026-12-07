package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/chart"
)

const (
	chartPoints = 120
	// More layers than colours cannot be told apart.
	defaultLayers = 8
	maxLayers     = 15
	chartNote     = "The graph is attached as an image. Times are UTC."
)

type chartInput struct {
	Dimensions []string `json:"dimensions,omitempty" jsonschema:"columns to stack the traffic by, like SrcAS; leave empty for the total"`
	timeInput
	Filter          string `json:"filter,omitempty" jsonschema:"Akvorado filter, like InIfBoundary = external"`
	Units           string `json:"units,omitempty" jsonschema:"l3bps (default), l2bps, pps, fps, inl2% or outl2%"`
	Limit           int    `json:"limit,omitempty" jsonschema:"layers before the rest is grouped as Other, at most 15 (default 8)"`
	BothDirections  bool   `json:"both_directions,omitempty" jsonschema:"also draw the opposite direction; only without dimensions"`
	ComparePrevious bool   `json:"compare_previous,omitempty" jsonschema:"also draw the preceding period; only without dimensions"`
}

type chartOutput struct {
	Note string `json:"note"`
	seriesOutput
}

func addChart(server *mcp.Server, h handlers) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "traffic_chart",
		Description: "Draw a graph of traffic over time from network flow data (Akvorado) as an image, shown to the user: " +
			"the total (optionally with the previous period or the opposite direction) or stacked by dimensions. Use it when the user asks for a graph or chart.",
		InputSchema: inputSchema[chartInput](chartArguments),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, h.trafficChart)
}

// trafficChart answers with the numbers as text and the graph as an image.
func (h handlers) trafficChart(ctx context.Context, _ *mcp.CallToolRequest, in chartInput) (*mcp.CallToolResult, any, error) {
	data, err := h.chartData(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	image, err := chart.Render(chartSpec(data, in))
	if err != nil {
		return nil, nil, err
	}
	for i := range data.Series {
		data.Series[i].Points = nil
	}
	data.Times = nil
	text, err := json.Marshal(chartOutput{Note: chartNote, seriesOutput: data})
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: string(text)},
		&mcp.ImageContent{Data: image, MIMEType: "image/png"},
	}}, nil, nil
}

func (h handlers) chartData(ctx context.Context, in chartInput) (seriesOutput, error) {
	if len(in.Dimensions) > 0 && (in.BothDirections || in.ComparePrevious) {
		return seriesOutput{}, errors.New("both_directions and compare_previous need a chart without dimensions")
	}
	if in.Limit == 0 {
		in.Limit = defaultLayers
	}
	data, err := h.timeSeries(ctx, seriesInput{
		Dimensions: in.Dimensions,
		queryInput: queryInput{timeInput: in.timeInput, Filter: in.Filter, Units: in.Units, Limit: in.Limit},
		Points:     chartPoints, IncludePoints: true,
		BothDirections: in.BothDirections, ComparePrevious: in.ComparePrevious,
	})
	if err == nil && len(data.Series) == 0 {
		err = errors.New("no data in this range, so there is nothing to draw")
	}
	return data, err
}

func chartSpec(data seriesOutput, in chartInput) chart.Spec {
	times, from, to := data.Times, 0, len(data.Times)
	if to >= trimFrom {
		from, to = 1, to-1
	}
	spec := chart.Spec{
		Title: fmt.Sprintf("Traffic %s to %s UTC",
			data.Start.Format("2006-01-02 15:04"), data.End.Format("2006-01-02 15:04")),
		Times: times[from:to],
		// Percentages of different interfaces do not add up.
		Stacked: len(in.Dimensions) > 0 && !strings.HasSuffix(data.Units, "%"),
		Format:  func(value float64) string { return readable(int64(value), data.Units) },
	}
	previousName := "previous period"
	if data.PreviousPeriod != nil {
		previousName = data.PreviousPeriod.ShiftedBy + " earlier"
	}
	// Other goes on top of the stack.
	ordered := slices.Clone(data.Series)
	slices.SortStableFunc(ordered, func(a, b series) int { return otherRank(a) - otherRank(b) })
	for _, s := range ordered {
		spec.Series = append(spec.Series, chart.Series{Name: seriesName(s, in.Dimensions, previousName), Values: s.Points[from:to]})
	}
	return spec
}

func otherRank(s series) int {
	if akvorado.IsOther(slices.Collect(maps.Values(s.Values))) {
		return 1
	}
	return 0
}

func seriesName(s series, dimensions []string, previousName string) string {
	parts := []string{}
	for _, dimension := range dimensions {
		if value, ok := s.Values[dimension]; ok {
			parts = append(parts, value)
		}
	}
	// The rest is "Other" in every dimension and needs saying once.
	if akvorado.IsOther(parts) {
		return akvorado.Other
	}
	if len(parts) > 0 {
		return strings.Join(parts, " / ")
	}
	name := "traffic"
	if s.Direction == reverseDirection {
		name = "reverse"
	}
	if s.PreviousPeriod {
		name += ", " + previousName
	}
	return name
}
