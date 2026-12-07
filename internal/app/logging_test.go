package app_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/app"
)

// Arguments can hold IP addresses, so only the tool, outcome and time are logged.
func TestToolCallsAreLogged(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	server, err := app.NewServer(app.Config{URL: "http://127.0.0.1:1"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	serverSide, clientSide := mcp.NewInMemoryTransports()
	session, err := server.Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.CallTool(ctx, &mcp.CallToolParams{Name: "validate_filter", Arguments: map[string]any{"filter": "SrcAddr = 192.0.2.7"}})
	if err != nil {
		t.Fatal(err)
	}
	// A name the server does not know is the client's text and stays out.
	_, _ = client.CallTool(ctx, &mcp.CallToolParams{Name: "ip-192.0.2.9"})
	_ = client.Close()
	_ = session.Wait()

	got := log.String()
	for _, want := range []string{`msg="tool call"`, "tool=validate_filter", "tool=unknown", "failed=true", "duration="} {
		if !strings.Contains(got, want) {
			t.Errorf("log lacks %q: %s", want, got)
		}
	}
	if strings.Contains(got, "192.0.2.7") {
		t.Errorf("arguments logged: %s", got)
	}
	if strings.Contains(got, "192.0.2.9") {
		t.Errorf("client text logged: %s", got)
	}
}
