package akvorado_test

import (
	"context"
	"net/http"
	"testing"
)

func TestHostAndUserAgentCanBeSet(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "akvorado.example.net" || r.UserAgent() != "probe" {
			t.Errorf("host = %q, agent = %q", r.Host, r.UserAgent())
		}
		reply(w, 200, `{"exporters":[]}`)
	}, http.Header{"Host": {"akvorado.example.net"}, "User-Agent": {"probe"}})
	if _, err := c.Exporters(context.Background()); err != nil {
		t.Fatal(err)
	}
}
