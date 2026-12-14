package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/chart"
)

// More paths than this cannot be followed by eye.
const maxSankeyPaths = 25

type sankeyInput struct {
	Dimensions []string `json:"dimensions" jsonschema:"two or more columns the paths run through, in order, like SrcAS, ExporterName and DstAS"`
	queryInput
	rankInput
}

type sankeyOutput struct {
	Note string `json:"note"`
	topOutput
}

func addSankey(server *mcp.Server, h handlers) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "traffic_sankey",
		Description: "Draw a Sankey diagram of traffic paths from network flow data (Akvorado) as an image, shown to the user: " +
			"how traffic flows across two or more dimensions, like SrcAS, InIfDescription, ExporterName and DstAS. " +
			"Use a filter such as InIfBoundary = external for inbound.",
		InputSchema: inputSchema[sankeyInput](sankeyArguments),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, h.trafficSankey)
}

// trafficSankey answers with the paths as text and the diagram as an image.
func (h handlers) trafficSankey(ctx context.Context, _ *mcp.CallToolRequest, in sankeyInput) (*mcp.CallToolResult, any, error) {
	if err := distinct(in.Dimensions); err != nil {
		return nil, nil, err
	}
	data, err := h.topTraffic(ctx, topInput{Dimensions: in.Dimensions, queryInput: in.queryInput, rankInput: in.rankInput})
	if err != nil {
		return nil, nil, err
	}
	// Rates below one unit per second round to 0 and have no width.
	if !slices.ContainsFunc(data.Rows, func(row topRow) bool { return row.Average > 0 }) {
		return nil, nil, errors.New("no data in this range, so there is nothing to draw")
	}
	image, err := chart.RenderSankey(sankeySpec(data, in.Dimensions))
	if err != nil {
		return nil, nil, err
	}
	text, err := json.Marshal(sankeyOutput{Note: chartNote, topOutput: data})
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: string(text)},
		&mcp.ImageContent{Data: image, MIMEType: "image/png"},
	}}, nil, nil
}

// distinct refuses a column named twice, whose values would overwrite each other.
func distinct(dimensions []string) error {
	seen := map[string]bool{}
	for _, name := range dimensions {
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("name each dimension once: %s is repeated", name)
		}
		seen[key] = true
	}
	return nil
}

func sankeySpec(data topOutput, dimensions []string) chart.SankeySpec {
	spec := chart.SankeySpec{
		Title: fmt.Sprintf("Traffic paths %s to %s UTC",
			data.Start.Format("2006-01-02 15:04"), data.End.Format("2006-01-02 15:04")),
		Columns: dimensions,
		Format:  func(value float64) string { return readable(int64(value), data.Units) },
	}
	for _, row := range data.Rows {
		path := make([]string, len(dimensions))
		for i, name := range dimensions {
			path[i] = row.Values[name]
		}
		spec.Flows = append(spec.Flows, chart.Flow{Path: path, Value: row.Average, Other: akvorado.IsOther(path)})
	}
	return spec
}
