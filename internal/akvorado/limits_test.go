package akvorado_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

func TestConcurrentRequestsAreBounded(t *testing.T) {
	var running, most atomic.Int32
	c := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		now := running.Add(1)
		for {
			seen := most.Load()
			if now <= seen || most.CompareAndSwap(seen, now) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		running.Add(-1)
		reply(w, 200, `{"exporters":[]}`)
	}, nil)
	var waiting sync.WaitGroup
	for range 40 {
		waiting.Go(func() {
			if _, err := c.Exporters(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	waiting.Wait()
	if got := most.Load(); got > akvorado.MaxConcurrentRequests {
		t.Errorf("%d requests at once", got)
	}
}

func TestUnreachableConsoleDoesNotLeakItsAddress(t *testing.T) {
	c, err := akvorado.New(akvorado.Options{BaseURL: "http://127.0.0.1:1/secret-prefix", Timeout: testTimeout})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Configuration(context.Background())
	if err == nil {
		t.Fatal("no error")
	}
	for _, leak := range []string{"127.0.0.1", "secret-prefix"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error leaks %q: %v", leak, err)
		}
	}
}
