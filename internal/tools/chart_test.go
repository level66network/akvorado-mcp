package tools_test

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/tools"
)

func chartResult(t *testing.T, api *fakeAPI, args map[string]any) (text string, image *mcp.ImageContent, failed bool) {
	t.Helper()
	result, err := connect(t, api).CallTool(context.Background(), &mcp.CallToolParams{Name: "traffic_chart", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range result.Content {
		switch c := content.(type) {
		case *mcp.TextContent:
			text += c.Text
		case *mcp.ImageContent:
			image = c
		}
	}
	return text, image, result.IsError
}

func TestChartReturnsImageAndSummary(t *testing.T) {
	line := timeline(5, 10, 20, 30, 20, 10, 5)
	api := &fakeAPI{lineResult: &line}
	text, image, failed := chartResult(t, api, nil)
	if failed || image == nil || image.MIMEType != "image/png" || !strings.HasPrefix(string(image.Data), "\x89PNG") {
		t.Fatalf("failed = %v, image = %v, text = %s", failed, image != nil, text)
	}
	wantContains(t, text, `"series"`, `"peak_at"`, "image")
	if strings.Contains(text, `"points"`) {
		t.Errorf("data points sent to the model: %s", text)
	}
	if api.line.Points != 120 || len(api.line.Dimensions) != 0 {
		t.Errorf("query = %+v", api.line)
	}
}

func TestChartSplitsByDimension(t *testing.T) {
	api := &fakeAPI{}
	_, image, failed := chartResult(t, api, map[string]any{"dimensions": []string{"SrcAS"}})
	if failed || image == nil || api.line.Limit != 8 {
		t.Errorf("failed = %v, limit = %d", failed, api.line.Limit)
	}
}

func TestChartBothDirections(t *testing.T) {
	api := &fakeAPI{}
	text, image, failed := chartResult(t, api, map[string]any{"both_directions": true, "compare_previous": true})
	if failed || image == nil || !api.line.Bidirectional || !api.line.PreviousPeriod {
		t.Errorf("failed = %v, text = %s", failed, text)
	}
}

func TestChartRejects(t *testing.T) {
	empty := timeline()
	empty.Rows, empty.Points, empty.Axis = nil, nil, nil
	empty.Average, empty.Min, empty.Max, empty.Last, empty.P95 = nil, nil, nil, nil, nil
	cases := map[string]struct {
		api  *fakeAPI
		args map[string]any
	}{
		"dimensions": {&fakeAPI{}, map[string]any{"dimensions": []string{"SrcAS"}, "both_directions": true}},
		"no data":    {&fakeAPI{lineResult: &empty}, nil},
		"limit":      {&fakeAPI{}, map[string]any{"limit": 40}},
	}
	for want, tc := range cases {
		text, image, failed := chartResult(t, tc.api, tc.args)
		if !failed || image != nil {
			t.Errorf("%s: succeeded", want)
		}
		wantContains(t, text, want)
	}
}

func TestChartsCanBeDisabled(t *testing.T) {
	session := connectWith(t, &fakeAPI{}, tools.Options{Now: clock, DisableCharts: true})
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		if tool.Name == "traffic_chart" || tool.Name == "traffic_sankey" {
			t.Errorf("%s is still offered", tool.Name)
		}
	}
	if len(listed.Tools) == 0 {
		t.Error("no tools left")
	}
}
