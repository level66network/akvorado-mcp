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

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func serve(t *testing.T, token string) string {
	t.Helper()
	server, err := app.NewServer(app.Config{URL: "http://akvorado.invalid"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Handler(server, token))
	t.Cleanup(srv.Close)
	return srv.URL
}

func listTools(url, token string) (int, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             url + "/mcp",
		HTTPClient:           &http.Client{Transport: bearer(token)},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = session.Close() }()
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		return 0, err
	}
	return len(res.Tools), nil
}

func TestHTTPWithToken(t *testing.T) {
	url := serve(t, "t0ken")
	if n, err := listTools(url, "t0ken"); err != nil || n != 10 {
		t.Errorf("tools = %d, %v", n, err)
	}
	for _, wrong := range []string{"", "t0ken2", "t0ke"} {
		if _, err := listTools(url, wrong); err == nil {
			t.Errorf("token %q accepted", wrong)
		}
	}
}

func TestHTTPWithoutToken(t *testing.T) {
	if n, err := listTools(serve(t, ""), ""); err != nil || n != 10 {
		t.Errorf("tools = %d, %v", n, err)
	}
}

func TestHealthNeedsNoToken(t *testing.T) {
	res, err := http.Get(serve(t, "t0ken") + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d", res.StatusCode)
	}
}

func TestCrossOriginRequestsAreRejected(t *testing.T) {
	req, err := http.NewRequest(http.MethodPost, serve(t, "")+"/mcp", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d", res.StatusCode)
	}
}
