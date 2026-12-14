// Package tools exposes an Akvorado console as MCP tools.
package tools

import (
	"context"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

// ErrInternal is what clients are told about a failure of this server itself.
var ErrInternal = errors.New("internal error in this server, see its log")

// API is what the tools need from Akvorado.
type API interface {
	Configuration(ctx context.Context) (akvorado.Configuration, error)
	Exporters(ctx context.Context) ([]string, error)
	Document(ctx context.Context, name string) (string, error)
	Averages(ctx context.Context, query akvorado.TableQuery) (akvorado.Table, error)
	Line(ctx context.Context, query akvorado.LineQuery) (akvorado.Line, error)
	Reverse(ctx context.Context, dimensions []string, filter string) (akvorado.Reversed, error)
	ValidateFilter(ctx context.Context, filter string) (akvorado.FilterValidation, error)
	CompleteFilter(ctx context.Context, query akvorado.CompleteQuery) ([]akvorado.Completion, error)
}

// Options configures the tools.
type Options struct {
	// Now is the clock used to resolve relative time ranges.
	Now func() time.Time
	// NetworkContext is the operator's description of their network.
	NetworkContext string
	// MaxRange is the longest range one query may cover, so that tools can keep
	// the ranges they choose themselves within it. Zero means no limit.
	MaxRange time.Duration
	// DisableCharts leaves out the tools that answer with an image.
	DisableCharts bool
}

type handlers struct {
	api            API
	now            func() time.Time
	networkContext string
	maxRange       time.Duration
}

// Names lists the tools Register can add.
var Names = []string{
	"describe_schema", "top_traffic", "traffic_over_time", "traffic_chart", "traffic_sankey",
	"compare_traffic",
	"explain_spike", "traffic_report", "filter_help", "validate_filter", "complete_filter",
}

// Register adds the Akvorado tools to the server.
func Register(server *mcp.Server, api API, options Options) {
	h := handlers{api: api, now: options.Now, networkContext: options.NetworkContext, maxRange: options.MaxRange}
	server.AddReceivingMiddleware(dropUnset)
	addTrafficTools(server, h)
	if !options.DisableCharts {
		addChart(server, h)
		addSankey(server, h)
	}
	addFilterTools(server, h)
}

func addTrafficTools(server *mcp.Server, h handlers) {
	add(server, "describe_schema",
		"Describe the network flow data (Akvorado): current time, dimensions, exporters and limits, with the operator's notes on the network. Call this first.",
		nil, h.describeSchema)
	add(server, "top_traffic",
		"Rank traffic in network flow data (Akvorado) by one or more dimensions, as the average rate over a time range. "+
			"Answers questions like which AS, address, port or interface carries the most traffic.",
		topArguments, h.topTraffic)
	add(server, "traffic_over_time",
		"Traffic over time from network flow data (Akvorado), with average, min, max, 95th percentile and peak time per series. "+
			"Without dimensions it returns the total. Use it for trends, spikes and comparisons. The first and last interval are often incomplete.",
		seriesArguments, h.trafficOverTime)
	add(server, "compare_traffic",
		"What changed in network flow data (Akvorado): rank the largest increases and drops between a time range and an earlier one. "+
			"Answers why traffic rose or fell. Values marked as upper bound were too small to be listed in that window, "+
			"so the real change is at least the one shown (approximately so for addresses and ports, "+
			"which Akvorado ranks by estimate).",
		compareArguments, h.compareTraffic)
	add(server, "explain_spike",
		"Why did traffic spike, from network flow data (Akvorado): finds the peak in a time range (or takes the window "+
			"you give), compares it with the traffic right before, and lists the AS numbers, countries, ports, addresses, interfaces and exporters behind the increase. "+
			"To drill down, call it again with a filter on the strongest contributor.",
		spikeArguments, h.explainSpike)
	add(server, "traffic_report",
		"Overview of network flow data (Akvorado) in one call: total traffic with 95th percentile and peak, and top lists of AS numbers, countries, "+
			"protocols and ports, interfaces, providers and exporters, with each entry's share. "+
			"Use it for questions like today's stats or a daily report.",
		reportArguments, h.trafficReport)
}

func addFilterTools(server *mcp.Server, h handlers) {
	add(server, "filter_help",
		"The filter syntax of this Akvorado instance, with examples. "+
			"Read it before writing any filter that is more than one simple condition.",
		nil, h.filterHelp)
	add(server, "validate_filter",
		"Check a filter expression without querying traffic.",
		nil, h.validateFilter)
	add(server, "complete_filter",
		"Find column names, operators or values usable in a filter, "+
			"for example the AS number of a network or the exact name of an interface.",
		completeArguments, h.completeFilter)
}

func add[In, Out any](
	server *mcp.Server, name, description string, narrow constraints, handler func(context.Context, In) (Out, error),
) {
	tool := &mcp.Tool{
		Name:        name,
		Description: description,
		InputSchema: inputSchema[In](narrow),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}
	mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		out, err := handler(ctx, in)
		return nil, out, err
	})
}
