package akvorado_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

// Generous: slow runners need seconds for the oversized response under -race.
const testTimeout = 30 * time.Second

func newClient(t *testing.T, h http.HandlerFunc, headers http.Header) *akvorado.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := akvorado.New(akvorado.Options{BaseURL: srv.URL + "/flows/", Headers: headers, Timeout: testTimeout})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func reply(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func TestNewRejectsInvalidBaseURL(t *testing.T) {
	for _, raw := range []string{"", "akvorado:8080", "ftp://akvorado", "http://", "http://a?x=1", "http://user:pw@a"} {
		if _, err := akvorado.New(akvorado.Options{BaseURL: raw}); err == nil {
			t.Errorf("New(%q) succeeded, want error", raw)
		}
	}
}

func TestConfigurationKeepsPathPrefixAndSendsHeaders(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/flows/api/v0/console/configuration" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Remote-User"); got != "mcp" {
			t.Errorf("Remote-User = %q", got)
		}
		reply(w, 200, `{"version":"2026.10.1","dimensions":["SrcAS"],"truncatable":["SrcAddr"],"dimensionsLimit":50}`)
	}, http.Header{"Remote-User": {"mcp"}})

	got, err := c.Configuration(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "2026.10.1" || got.DimensionsLimit != 50 || got.Dimensions[0] != "SrcAS" {
		t.Errorf("got %+v", got)
	}
}

// The console's table view averages over the time span holding data, which
// inflates sporadic traffic. Line averages cover the whole requested range.
func TestAveragesCoverTheWholeRange(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/flows/api/v0/console/graph/line" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["units"] != "l3bps" || body["limitType"] != "avg" || body["start"] != "2026-01-01T00:00:00Z" ||
			body["points"] != float64(20) || body["bidirectional"] != true {
			t.Errorf("body = %v", body)
		}
		reply(w, 200, `{"rows":[["13335: Cloudflare"],["Other"],["15169: Google"]],"average":[40,0,6],"total":[151200,0,25200],"axis":[1,1,2]}`)
	}, nil)

	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got, err := c.Averages(context.Background(), akvorado.TableQuery{Query: akvorado.Query{
		Start: start, End: start.Add(time.Hour), Dimensions: []string{"SrcAS"},
		Limit: 10, LimitType: "avg", Units: "l3bps",
	}, Bidirectional: true})
	if err != nil {
		t.Fatal(err)
	}
	// The empty Other row fills gaps in the graph and carries no traffic.
	want := akvorado.Table{
		Rows: [][]string{{"13335: Cloudflare"}, {"15169: Google"}},
		Xps:  []int64{42, 7}, Axis: []int{1, 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestAveragesRejectsInconsistentAnswer(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, 200, `{"rows":[["a"]],"total":[],"axis":[1]}`)
	}, nil)
	if _, err := c.Averages(context.Background(), akvorado.TableQuery{}); err == nil {
		t.Error("inconsistent answer accepted")
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"api message", func(w http.ResponseWriter, _ *http.Request) {
			reply(w, 400, `{"message":"Unknown column name Foo"}`)
		}, "Unknown column name Foo"},
		{"unauthorized", func(w http.ResponseWriter, _ *http.Request) {
			reply(w, 401, `{"message":"No user logged in."}`)
		}, "401 Unauthorized"},
		{"redirect to login", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://login.example.com/", http.StatusFound)
		}, "redirect"},
		{"html instead of json", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "<html>sign in</html>")
		}, "invalid JSON"},
		{"non-JSON error", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}, "502"},
		{"oversized", func(w http.ResponseWriter, _ *http.Request) {
			reply(w, 200, `{"version":"`+strings.Repeat("a", 17<<20)+`"}`)
		}, "too large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newClient(t, tc.handler, nil).Configuration(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestExportersLineAndFilters(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/flows/api/v0/console/") {
		case "widget/exporters":
			reply(w, 200, `{"exporters":["edge1"]}`)
		case "graph/line":
			reply(w, 200, `{"t":["2026-01-01T00:00:00Z"],"rows":[["a"]],"points":[[1]],"axis":[1],"average":[1],"min":[1],"max":[1],"last":[1],"95th":[1]}`)
		case "filter/validate":
			reply(w, 200, `{"message":"ok","parsed":"SrcAS = 1"}`)
		case "filter/complete":
			reply(w, 200, `{"completions":[{"label":"edge1","detail":"exporter name","quoted":true}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}, nil)
	ctx := context.Background()

	exporters, err := c.Exporters(ctx)
	if err != nil || len(exporters) != 1 {
		t.Errorf("Exporters = %v, %v", exporters, err)
	}
	line, err := c.Line(ctx, akvorado.LineQuery{})
	if err != nil || len(line.P95) != 1 || len(line.Time) != 1 {
		t.Errorf("Line = %+v, %v", line, err)
	}
	valid, err := c.ValidateFilter(ctx, "SrcAS = 1")
	if err != nil || valid.Message != "ok" {
		t.Errorf("ValidateFilter = %+v, %v", valid, err)
	}
	completions, err := c.CompleteFilter(ctx, akvorado.CompleteQuery{What: "value", Column: "ExporterName"})
	if err != nil || len(completions) != 1 || !completions[0].Quoted {
		t.Errorf("CompleteFilter = %+v, %v", completions, err)
	}
}

func TestReverse(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/flows/api/v0/console/graph/reverse" || string(body) != `{"dimensions":["SrcAS"],"filter":"InIfName = \"x\""}` {
			t.Errorf("unexpected request %s %s", r.URL.Path, body)
		}
		reply(w, 200, `{"dimensions":["DstAS"],"filter":"OutIfName = \"x\""}`)
	}, nil)
	got, err := c.Reverse(context.Background(), []string{"SrcAS"}, `InIfName = "x"`)
	if err != nil || got.Dimensions[0] != "DstAS" || got.Filter != `OutIfName = "x"` {
		t.Errorf("Reverse = %+v, %v", got, err)
	}
}

func TestDocumentReturnsMarkdown(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/flows/api/v0/console/docs/console" || r.Header.Get("Accept") != "text/markdown" {
			t.Errorf("unexpected request %s %s %q", r.Method, r.URL.Path, r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = io.WriteString(w, "# Web console\n")
	}, nil)
	got, err := c.Document(context.Background(), "console")
	if err != nil || got != "# Web console\n" {
		t.Errorf("Document = %q, %v", got, err)
	}
}

func TestDocumentRejectsHTML(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<html>sign in</html>")
	}, nil)
	if _, err := c.Document(context.Background(), "console"); err == nil {
		t.Error("HTML accepted as documentation")
	}
}

func TestHeadersOverPlainHTTPAreWarnedAbout(t *testing.T) {
	var logged strings.Builder
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	for _, c := range []struct {
		url     string
		headers http.Header
		warns   bool
	}{
		{"http://console.example", http.Header{"Authorization": {"Bearer x"}}, true},
		{"https://console.example", http.Header{"Authorization": {"Bearer x"}}, false},
		{"http://console.example", nil, false},
	} {
		logged.Reset()
		if _, err := akvorado.New(akvorado.Options{BaseURL: c.url, Headers: c.headers}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(logged.String(), "cleartext"); got != c.warns {
			t.Errorf("%s with %d headers: warned = %v, log = %q", c.url, len(c.headers), got, logged.String())
		}
	}
}
