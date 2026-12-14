package tools_test

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

func sankeyResult(t *testing.T, api *fakeAPI, args map[string]any) (text string, image *mcp.ImageContent, failed bool) {
	t.Helper()
	result, err := connect(t, api).CallTool(context.Background(), &mcp.CallToolParams{Name: "traffic_sankey", Arguments: args})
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

func TestSankeyReturnsImageAndPaths(t *testing.T) {
	api := &fakeAPI{}
	text, image, failed := sankeyResult(t, api, map[string]any{
		"dimensions": []string{"SrcAS", "DstCountry"}, "filter": "InIfBoundary = external"})
	if failed || image == nil || image.MIMEType != "image/png" || !strings.HasPrefix(string(image.Data), "\x89PNG") {
		t.Fatalf("failed = %v, text = %s", failed, text)
	}
	wantContains(t, text, `"rows"`, `"SrcAS":"64500: Example"`, `"average":900`, "image")
	if api.table.Limit != 10 || api.table.Filter != "InIfBoundary = external" {
		t.Errorf("query = %+v", api.table)
	}
}

func TestSankeyRejects(t *testing.T) {
	two := []string{"SrcAS", "DstAS"}
	cases := []struct {
		want string
		api  *fakeAPI
		args map[string]any
	}{
		{"dimensions", &fakeAPI{}, map[string]any{"dimensions": []string{"SrcAS"}}},
		{"once", &fakeAPI{}, map[string]any{"dimensions": []string{"SrcAS", "srcas"}}},
		{"limit", &fakeAPI{}, map[string]any{"dimensions": two, "limit": 26}},
		{"units", &fakeAPI{}, map[string]any{"dimensions": two, "units": "inl2%"}},
		{"no data", &fakeAPI{tables: []akvorado.Table{{}}}, map[string]any{"dimensions": two}},
		// Traffic too small to show is no data either.
		{"no data", &fakeAPI{tables: []akvorado.Table{{Rows: [][]string{{"a", "b"}}, Xps: []int64{0}, Axis: []int{1}}}},
			map[string]any{"dimensions": two}},
	}
	for _, tc := range cases {
		text, image, failed := sankeyResult(t, tc.api, tc.args)
		if !failed || image != nil {
			t.Errorf("%s: succeeded", tc.want)
		}
		wantContains(t, text, tc.want)
	}
}
