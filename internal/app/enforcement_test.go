package app_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/app"
	"github.com/level66network/akvorado-mcp/internal/guard"
)

// The limits of the configuration must be in force on the server that is built.
func TestServerAppliesLimits(t *testing.T) {
	var graphs atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/graph/") {
			graphs.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"dimensions":["SrcAS","SrcAddr"],"dimensionsLimit":50}`)
	}))
	t.Cleanup(upstream.Close)
	client := connectApp(t, app.Config{URL: upstream.URL, Limits: guard.Limits{
		Hidden: []string{"SrcAddr"}, MaxRange: time.Hour,
	}})
	ctx := context.Background()
	for _, tc := range []struct {
		tool, want string
		args       map[string]any
	}{
		{"top_traffic", "hidden", map[string]any{"dimensions": []string{"SrcAddr"}}},
		{"top_traffic", "too long", map[string]any{"dimensions": []string{"SrcAS"}, "last": "2h"}},
		{"traffic_sankey", "hidden", map[string]any{"dimensions": []string{"SrcAddr", "SrcAS"}}},
		{"traffic_sankey", "too long", map[string]any{"dimensions": []string{"SrcAS", "DstAS"}, "last": "2h"}},
	} {
		result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil || !result.IsError {
			t.Fatalf("%s %s: result = %+v, %v", tc.tool, tc.want, result, err)
		}
		if text := result.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, tc.want) {
			t.Errorf("%s: error = %s, want %q", tc.tool, text, tc.want)
		}
	}
	if graphs.Load() != 0 {
		t.Errorf("%d graph queries got through", graphs.Load())
	}
}

// A batch would let one request start any number of tool calls at once.
func TestBatchesAreRefused(t *testing.T) {
	url := serve(t, "")
	for body, refused := range map[string]bool{
		` [{"jsonrpc":"2.0","id":1,"method":"tools/list"}]`: true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`:    false,
	} {
		req, err := http.NewRequest(http.MethodPost, url+"/mcp", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if got := resp.StatusCode == http.StatusBadRequest; got != refused {
			t.Errorf("%s: status %d", body, resp.StatusCode)
		}
	}
}
