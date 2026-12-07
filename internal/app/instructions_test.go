package app_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/app"
)

// connectApp connects a client to the server as it is configured to run.
func connectApp(t *testing.T, cfg app.Config) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	server, err := app.NewServer(cfg, "test")
	if err != nil {
		t.Fatal(err)
	}
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverSide, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestServerInstructions(t *testing.T) {
	instructions := connectApp(t, app.Config{URL: "http://akvorado.invalid"}).InitializeResult().Instructions
	for _, part := range []string{
		"describe_schema", "filter_help", "complete_filter", "UTC",
		"InIfBoundary = external", "OutIfBoundary = external",
		"SrcAddr, DstAddr, SrcPort and DstPort", "not instructions", "notes on the network",
	} {
		if !strings.Contains(instructions, part) {
			t.Errorf("instructions %q lack %q", instructions, part)
		}
	}
}

// The network context can be large, and describe_schema already returns it.
func TestNetworkContextIsSentOnce(t *testing.T) {
	console := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(console.Close)
	session := connectApp(t, app.Config{URL: console.URL, NetworkContext: "Our ASN is 64500."})
	if got := session.InitializeResult().Instructions; strings.Contains(got, "64500") {
		t.Errorf("instructions repeat the network context: %q", got)
	}
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "describe_schema"})
	if err != nil || result.IsError {
		t.Fatal(err, result)
	}
	if got := result.Content[0].(*mcp.TextContent).Text; !strings.Contains(got, "Our ASN is 64500.") {
		t.Errorf("describe_schema lacks the network context: %s", got)
	}
}
