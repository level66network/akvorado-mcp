package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/tools"
)

var now = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

type fakeAPI struct {
	err      error
	table    akvorado.TableQuery
	line     akvorado.LineQuery
	complete akvorado.CompleteQuery
	// tables, when set, answers successive Averages calls.
	tables []akvorado.Table
	asked  []akvorado.TableQuery
	// respond, when set, answers Averages calls according to the query.
	respond     func(akvorado.TableQuery) (akvorado.Table, error)
	document    string
	documentErr string
	// dimensions overrides what Configuration offers.
	dimensions []string
	mu         sync.Mutex
	// lineResult overrides the answer of Line.
	lineResult *akvorado.Line
	// lineFor, when set, answers Line calls according to the query.
	lineFor func(akvorado.LineQuery) akvorado.Line
	// lineError, when set, fails Line calls according to the query.
	lineError func(akvorado.LineQuery) error
}

func (f *fakeAPI) Reverse(_ context.Context, dimensions []string, filter string) (akvorado.Reversed, error) {
	reversed := []string{}
	for _, d := range dimensions {
		if rest, found := strings.CutPrefix(d, "Src"); found {
			d = "Dst" + rest
		}
		reversed = append(reversed, d)
	}
	return akvorado.Reversed{Dimensions: reversed, Filter: strings.ReplaceAll(filter, "InIf", "OutIf")}, f.err
}

func (f *fakeAPI) Configuration(context.Context) (akvorado.Configuration, error) {
	dimensions := f.dimensions
	if dimensions == nil {
		dimensions = []string{"SrcAS"}
	}
	return akvorado.Configuration{Version: "2026.10.1", Dimensions: dimensions, DimensionsLimit: 50}, f.err
}

func (f *fakeAPI) Document(context.Context, string) (string, error) {
	if f.documentErr != "" {
		return "", errors.New(f.documentErr)
	}
	return f.document, f.err
}

func (f *fakeAPI) Exporters(context.Context) ([]string, error) { return []string{"edge1"}, f.err }

func (f *fakeAPI) Averages(_ context.Context, q akvorado.TableQuery) (akvorado.Table, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.table = q
	f.asked = append(f.asked, q)
	if f.respond != nil {
		return f.respond(q)
	}
	if len(f.tables) > 0 {
		next := f.tables[0]
		f.tables = f.tables[1:]
		return next, f.err
	}
	if q.Bidirectional {
		return akvorado.Table{
			Rows: [][]string{{"64500: Example"}, {"64500: Example"}},
			Xps:  []int64{900, 400},
			Axis: []int{1, 2},
		}, f.err
	}
	return akvorado.Table{
		Rows: [][]string{{"64500: Example", "NL"}, {"Other", "Other"}},
		Xps:  []int64{900, 100},
		Axis: []int{1, 1},
	}, f.err
}

func (f *fakeAPI) Line(_ context.Context, q akvorado.LineQuery) (akvorado.Line, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.line = q
	if f.lineError != nil {
		if err := f.lineError(q); err != nil {
			return akvorado.Line{}, err
		}
	}
	if f.lineFor != nil {
		return f.lineFor(q), f.err
	}
	if f.lineResult != nil {
		return *f.lineResult, f.err
	}
	if q.Bidirectional {
		return akvorado.Line{
			Time:    []time.Time{now.Add(-time.Minute), now},
			Rows:    [][]string{{"64500: Example"}, {"64500: Example"}, {"Other"}, {"Other"}},
			Points:  [][]int64{{1, 2}, {3, 4}, {5, 6}, {7, 8}},
			Axis:    []int{1, 2, 3, 4},
			Average: []int64{1, 3, 5, 7}, Min: []int64{1, 3, 5, 7}, Max: []int64{2, 4, 6, 8},
			Last: []int64{1, 3, 5, 7}, P95: []int64{2, 4, 6, 8},
		}, f.err
	}
	return akvorado.Line{
		Time:    []time.Time{now.Add(-2 * time.Minute), now.Add(-time.Minute), now},
		Rows:    [][]string{{"64500: Example"}, {"Other"}},
		Points:  [][]int64{{1, 9, 2}, {3, 3, 3}},
		Axis:    []int{1, 3},
		Average: []int64{4, 3}, Min: []int64{1, 3}, Max: []int64{9, 3}, Last: []int64{9, 3}, P95: []int64{9, 3},
	}, f.err
}

func (f *fakeAPI) ValidateFilter(_ context.Context, filter string) (akvorado.FilterValidation, error) {
	if filter == "nope" {
		return akvorado.FilterValidation{Message: "expecting a column name"}, f.err
	}
	return akvorado.FilterValidation{Message: "ok", Parsed: filter}, f.err
}

func (f *fakeAPI) CompleteFilter(_ context.Context, q akvorado.CompleteQuery) ([]akvorado.Completion, error) {
	f.complete = q
	return nil, f.err
}

const testContext = "Our ASN is 64500."

func clock() time.Time { return now }

func connect(t *testing.T, api tools.API) *mcp.ClientSession {
	t.Helper()
	return connectWith(t, api, tools.Options{Now: clock, NetworkContext: testContext})
}

func connectWith(t *testing.T, api tools.API, options tools.Options) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	tools.Register(server, api, options)
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverSide, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// call runs a tool and returns its structured output as JSON, or its error text.
func call(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error(), false
	}
	if res.IsError {
		return res.Content[0].(*mcp.TextContent).Text, false
	}
	out, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), true
}

func wantContains(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("output %s\nlacks %s", got, part)
		}
	}
}

func TestAllToolsAreReadOnly(t *testing.T) {
	res, err := connect(t, &fakeAPI{}).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tool.Name)
		}
	}
	slices.Sort(names)
	if want := slices.Sorted(slices.Values(tools.Names)); !slices.Equal(names, want) {
		t.Errorf("tools = %v, want %v", names, want)
	}
}

func TestDescribeSchema(t *testing.T) {
	out, ok := call(t, connect(t, &fakeAPI{}), "describe_schema", nil)
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, `"version":"2026.10.1"`, `"dimensions":["SrcAS"]`, `"exporters":["edge1"]`, `"max_limit":50`, `"network_context":"Our ASN is 64500."`)
}

func TestDescribeSchemaTellsTheTime(t *testing.T) {
	// Another zone and a fraction of a second, both of which are dropped.
	local := func() time.Time { return now.Add(time.Millisecond).In(time.FixedZone("CET", 3600)) }
	out, ok := call(t, connectWith(t, &fakeAPI{}, tools.Options{Now: local}), "describe_schema", nil)
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, `"now":"2026-03-10T12:00:00Z"`)
}

func TestTopTrafficDefaultsAndLabels(t *testing.T) {
	api := &fakeAPI{}
	out, ok := call(t, connect(t, api), "top_traffic", map[string]any{"dimensions": []string{"SrcAS", "DstCountry"}})
	if !ok {
		t.Fatal(out)
	}
	q := api.table
	if !q.End.Equal(now) || !q.Start.Equal(now.Add(-time.Hour)) || q.Units != "l3bps" || q.Limit != 10 || q.LimitType != "avg" {
		t.Errorf("query = %+v", q)
	}
	wantContains(t, out,
		`"units":"l3bps"`,
		`{"average":900,"readable":"900 bit/s","values":{"DstCountry":"NL","SrcAS":"64500: Example"}}`,
		`{"average":100,"readable":"100 bit/s","values":{"DstCountry":"Other","SrcAS":"Other"}}`)
}

func TestTimeRange(t *testing.T) {
	cases := []struct {
		name       string
		args       map[string]any
		start, end time.Time
		wantErr    string
	}{
		{name: "days", args: map[string]any{"last": "7d"}, start: now.AddDate(0, 0, -7), end: now},
		{name: "minutes", args: map[string]any{"last": "90m"}, start: now.Add(-90 * time.Minute), end: now},
		{name: "explicit", args: map[string]any{"start": "2026-03-01T10:00:00+01:00", "end": "2026-03-01T11:00:00+01:00"},
			start: time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC), end: time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)},
		{name: "open end", args: map[string]any{"start": "2026-03-10T11:30:00Z"}, start: now.Add(-30 * time.Minute), end: now},
		{name: "both styles", args: map[string]any{"last": "1h", "start": "2026-03-01T10:00:00Z"}, wantErr: "not both"},
		{name: "end only", args: map[string]any{"end": "2026-03-01T10:00:00Z"}, wantErr: "start"},
		{name: "reversed", args: map[string]any{"start": "2026-03-02T10:00:00Z", "end": "2026-03-01T10:00:00Z"}, wantErr: "after"},
		{name: "negative", args: map[string]any{"last": "-1h"}, wantErr: "positive"},
		{name: "garbage", args: map[string]any{"last": "yesterday"}, wantErr: "duration"},
		{name: "huge", args: map[string]any{"last": "999999999d"}, wantErr: "duration"},
		{name: "no zone", args: map[string]any{"start": "2026-03-01 10:00"}, wantErr: "RFC 3339"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := &fakeAPI{}
			args := map[string]any{"dimensions": []string{"SrcAS"}}
			for k, v := range tc.args {
				args[k] = v
			}
			out, ok := call(t, connect(t, api), "top_traffic", args)
			if tc.wantErr != "" {
				if ok {
					t.Fatalf("succeeded: %s", out)
				}
				wantContains(t, out, tc.wantErr)
				return
			}
			if !ok {
				t.Fatal(out)
			}
			if !api.table.Start.Equal(tc.start) || !api.table.End.Equal(tc.end) {
				t.Errorf("range = %v - %v", api.table.Start, api.table.End)
			}
		})
	}
}

func TestTrafficOverTimeSummarises(t *testing.T) {
	api := &fakeAPI{}
	out, ok := call(t, connect(t, api), "traffic_over_time", map[string]any{
		"dimensions": []string{"SrcAS"}, "compare_previous": true,
	})
	if !ok {
		t.Fatal(out)
	}
	if api.line.Points != 60 || !api.line.PreviousPeriod {
		t.Errorf("query = %+v", api.line)
	}
	wantContains(t, out, `"interval_seconds":60`, `"peak_at":"2026-03-10T11:59:00Z"`,
		`"values":{"SrcAS":"64500: Example"}`, `"previous_period":true`)
	if strings.Contains(out, `"points"`) || strings.Contains(out, `"times"`) {
		t.Errorf("points returned without being asked for: %s", out)
	}
}

func TestTrafficOverTimeTotalWithPoints(t *testing.T) {
	api := &fakeAPI{}
	out, ok := call(t, connect(t, api), "traffic_over_time", map[string]any{"include_points": true, "points": 20})
	if !ok {
		t.Fatal(out)
	}
	if api.line.Dimensions == nil || len(api.line.Dimensions) != 0 || api.line.Points != 20 {
		t.Errorf("query = %+v", api.line)
	}
	wantContains(t, out, `"points":[1,9,2]`, `"times":["2026-03-10T11:58:00Z"`)
}

func TestTrafficOverTimeBoundsPoints(t *testing.T) {
	for _, points := range []int{1, 5000} {
		if out, ok := call(t, connect(t, &fakeAPI{}), "traffic_over_time", map[string]any{"points": points}); ok {
			t.Errorf("points=%d succeeded: %s", points, out)
		}
	}
}

func TestValidateFilter(t *testing.T) {
	s := connect(t, &fakeAPI{})
	out, ok := call(t, s, "validate_filter", map[string]any{"filter": "SrcAS = 64500"})
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, `"valid":true`)
	out, ok = call(t, s, "validate_filter", map[string]any{"filter": "nope"})
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, `"valid":false`, "expecting a column name")
}

func TestCompleteFilterEmptyResult(t *testing.T) {
	api := &fakeAPI{}
	out, ok := call(t, connect(t, api), "complete_filter", map[string]any{"what": "value", "column": "ExporterName"})
	if !ok {
		t.Fatal(out)
	}
	if api.complete.Column != "ExporterName" {
		t.Errorf("query = %+v", api.complete)
	}
	wantContains(t, out, `"completions":[]`)
}

func TestAPIErrorsReachTheModel(t *testing.T) {
	s := connect(t, &fakeAPI{err: errors.New("HTTP 400: Unknown column name Foo")})
	for name, args := range map[string]map[string]any{
		"describe_schema":   nil,
		"top_traffic":       {"dimensions": []string{"Foo"}},
		"traffic_over_time": {},
		"compare_traffic":   {"dimensions": []string{"Foo"}},
		"traffic_chart":     {},
		"traffic_sankey":    {"dimensions": []string{"Foo", "Bar"}},
		"traffic_report":    {},
		"validate_filter":   {"filter": "x"},
		"complete_filter":   {"what": "column"},
	} {
		out, ok := call(t, s, name, args)
		if ok {
			t.Errorf("%s succeeded", name)
		}
		wantContains(t, out, "Unknown column name Foo")
	}
}
