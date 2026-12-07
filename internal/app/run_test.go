package app_test

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/app"
)

// freeAddress returns a loopback address nothing listens on.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func TestRunServesUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	address := freeAddress(t)
	stopped := make(chan error, 1)
	go func() { stopped <- app.Run(ctx, app.Config{URL: "http://a", Listen: address}, "test") }()
	for {
		resp, err := http.Get("http://" + address + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("status = %d", resp.StatusCode)
			}
			break
		}
		if ctx.Err() != nil {
			t.Fatal("never served: ", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

func TestRunReportsStartupErrors(t *testing.T) {
	for name, cfg := range map[string]app.Config{
		"bad url":    {URL: "nope"},
		"bad listen": {URL: "http://a", Listen: "127.0.0.1:999999"},
	} {
		if err := app.Run(context.Background(), cfg, "test"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
