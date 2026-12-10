package app_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/app"
)

const (
	patience   = 5 * time.Second
	lateStart  = 50 * time.Millisecond
	retryAfter = 10 * time.Millisecond
)

// hanging serves MCP in front of a console that never answers. It reports the
// queries that arrive and those that are given up.
func hanging(t *testing.T) (url string, arrived, abandoned chan struct{}) {
	t.Helper()
	arrived, abandoned = make(chan struct{}, 100), make(chan struct{}, 100)
	release := make(chan struct{})
	console := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// The server only notices a dropped connection once the body is read.
		_, _ = io.Copy(io.Discard, r.Body)
		arrived <- struct{}{}
		select {
		case <-r.Context().Done():
			abandoned <- struct{}{}
		case <-release:
		}
	}))
	t.Cleanup(console.Close)
	server, err := app.NewServer(app.Config{URL: console.URL}, "test")
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(app.Handler(server, ""))
	t.Cleanup(front.Close)
	// Runs first, so that a failing test does not leave calls to wait for.
	t.Cleanup(func() { close(release) })
	return front.URL, arrived, abandoned
}

// callTool starts a tool call that queries the console and returns its status.
func callTool(ctx context.Context, url, version string) (int, error) {
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"validate_filter","arguments":{"filter":"x"}}}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/mcp", strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

func await(t *testing.T, signal chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(patience):
		t.Fatal(what)
	}
}

// The MCP library keeps a call running after its client is gone.
func TestAbandonedCallsAreCancelled(t *testing.T) {
	for _, version := range []string{"2025-03-26", "2025-06-18", "2025-11-25"} {
		t.Run(version, func(t *testing.T) {
			url, arrived, abandoned := hanging(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() { _, _ = callTool(ctx, url, version) }()
			await(t, arrived, "no query reached the console")
			cancel()
			await(t, abandoned, "the query was not given up")
		})
	}
}

// holdSlot keeps one call in flight until the context ends. A call that is
// turned away, as when a probe took its slot first, asks again: the test needs
// every slot taken before it looks for the refusal.
func holdSlot(ctx context.Context, url string) {
	for ctx.Err() == nil {
		if status, _ := callTool(ctx, url, "2025-06-18"); status != http.StatusServiceUnavailable {
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(retryAfter):
		}
	}
}

func TestConcurrentCallsAreCapped(t *testing.T) {
	url, arrived, abandoned := hanging(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for i := range app.MaxConcurrentCalls {
		// The last call comes late, as on a slow runner: a probe has taken its
		// slot by then.
		late := i == app.MaxConcurrentCalls-1
		go func() {
			if late {
				time.Sleep(lateStart)
			}
			holdSlot(ctx, url)
		}()
	}
	// Only as many queries as the client allows reach the console, the other
	// calls wait for their turn.
	for range akvorado.MaxConcurrentRequests {
		await(t, arrived, "queries missing")
	}
	deadline := time.Now().Add(patience)
	for {
		probe, stop := context.WithTimeout(context.Background(), 200*time.Millisecond)
		status, _ := callTool(probe, url, "2025-06-18")
		stop()
		if status == http.StatusServiceUnavailable {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a call beyond the limit got status %d", status)
		}
	}
	health, err := http.Get(url + "/healthz")
	if err != nil || health.StatusCode != http.StatusOK {
		t.Fatalf("health = %v, %v", health, err)
	}
	_ = health.Body.Close()
	// Slots come back when their clients leave.
	cancel()
	await(t, abandoned, "queries not given up")
	for {
		probe, stop := context.WithTimeout(context.Background(), 200*time.Millisecond)
		status, err := callTool(probe, url, "2025-06-18")
		stop()
		if status != http.StatusServiceUnavailable && (status != 0 || errors.Is(err, context.DeadlineExceeded)) {
			return
		}
		if time.Now().After(deadline.Add(patience)) {
			t.Fatal("slots were not released")
		}
	}
}
