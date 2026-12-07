package akvorado

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// watcher records how many request slots are taken while it is decoded.
type watcher struct {
	client *Client
	taken  int
}

func (w *watcher) UnmarshalJSON([]byte) error {
	w.taken = len(w.client.slots)
	return nil
}

// Large answers waiting to be decoded must count towards the limit.
func TestSlotIsHeldWhileDecoding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	client, err := New(Options{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	seen := &watcher{client: client}
	if err := client.do(context.Background(), http.MethodGet, "configuration", nil, seen); err != nil {
		t.Fatal(err)
	}
	if seen.taken != 1 || len(client.slots) != 0 {
		t.Errorf("slots while decoding = %d, after = %d", seen.taken, len(client.slots))
	}
}
