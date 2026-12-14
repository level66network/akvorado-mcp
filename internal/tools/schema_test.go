package tools_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	anyUnits      = `"default":"l3bps","enum":["l3bps","l2bps","pps","fps","inl2%","outl2%"],"type":"string"`
	summableUnits = `"default":"l3bps","enum":["l3bps","l2bps","pps","fps"],"type":"string"`
	ranks         = `"default":"avg","enum":["avg","max","last"],"type":"string"`
	truncateV4    = `"maximum":32,"minimum":0,"type":"integer"`
	truncateV6    = `"maximum":128,"minimum":0,"type":"integer"`
	rowLimit      = `"default":10,"minimum":0,"type":"integer"`
	columns       = `"items":{"type":"string"},"type":"array"`
	someColumns   = `"items":{"type":"string"},"minItems":1,"type":"array"`
)

// wantArguments is what the schema of each argument has to say, besides its
// description. An empty value means the tool does not take the argument.
var wantArguments = map[string]map[string]string{
	"top_traffic": {"dimensions": someColumns, "units": anyUnits, "rank_by": ranks, "limit": rowLimit,
		"truncate_v4": truncateV4, "truncate_v6": truncateV6},
	"traffic_over_time": {"dimensions": columns, "units": anyUnits, "rank_by": ranks, "limit": rowLimit,
		"truncate_v4": truncateV4, "truncate_v6": truncateV6,
		"points": `"default":60,"maximum":500,"minimum":5,"type":"integer"`},
	"traffic_chart": {"dimensions": columns, "units": anyUnits,
		"limit": `"default":8,"maximum":15,"minimum":0,"type":"integer"`},
	"traffic_sankey": {"dimensions": `"items":{"type":"string"},"minItems":2,"type":"array"`, "units": summableUnits, "rank_by": ranks,
		"limit": `"default":10,"maximum":25,"minimum":0,"type":"integer"`, "truncate_v4": truncateV4, "truncate_v6": truncateV6},
	"compare_traffic": {"dimensions": someColumns, "units": summableUnits, "limit": rowLimit,
		"truncate_v4": truncateV4, "truncate_v6": truncateV6, "rank_by": ""},
	"explain_spike": {"units": summableUnits, "limit": `"default":3,"minimum":0,"type":"integer"`},
	"traffic_report": {"units": summableUnits, "limit": rowLimit,
		"truncate_v4": truncateV4, "truncate_v6": truncateV6,
		"sections": `"default":["asns","countries","services","interfaces","exporters"],` +
			`"items":{"enum":["asns","countries","services","addresses","interfaces","exporters"],"type":"string"},"type":"array"`},
	"complete_filter": {"what": `"enum":["column","operator","value"],"type":"string"`},
}

// argumentSchemas lists the schema of every argument of every tool, without the
// descriptions.
func argumentSchemas(t *testing.T) map[string]map[string]string {
	t.Helper()
	listed, err := connect(t, &fakeAPI{}).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]string{}
	for _, tool := range listed.Tools {
		schema, _ := tool.InputSchema.(map[string]any)
		properties, _ := schema["properties"].(map[string]any)
		out[tool.Name] = map[string]string{}
		for name, property := range properties {
			fields, _ := property.(map[string]any)
			delete(fields, "description")
			encoded, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			out[tool.Name][name] = string(encoded[1 : len(encoded)-1])
		}
	}
	return out
}

func TestSchemasDescribeTheArguments(t *testing.T) {
	got := argumentSchemas(t)
	for tool, arguments := range wantArguments {
		for name, want := range arguments {
			if got[tool][name] != want {
				t.Errorf("%s %s:\n got %s\nwant %s", tool, name, got[tool][name], want)
			}
		}
	}
}

func TestSchemasRefuseOtherValues(t *testing.T) {
	one := []string{"SrcAS"}
	cases := []struct {
		tool, name string
		args       map[string]any
	}{
		{"top_traffic", "units", map[string]any{"dimensions": one, "units": "L3BPS"}},
		{"top_traffic", "rank_by", map[string]any{"dimensions": one, "rank_by": "min"}},
		{"top_traffic", "truncate_v4", map[string]any{"dimensions": one, "truncate_v4": 33}},
		{"top_traffic", "dimensions", map[string]any{"dimensions": nil}},
		{"compare_traffic", "rank_by", map[string]any{"dimensions": one, "rank_by": "last"}},
		{"traffic_over_time", "points", map[string]any{"points": 4}},
		{"traffic_report", "sections", map[string]any{"sections": []string{"ASNS"}}},
		{"complete_filter", "what", map[string]any{"what": ""}},
	}
	for _, tc := range cases {
		api := &fakeAPI{}
		out, ok := call(t, connect(t, api), tc.tool, tc.args)
		if ok {
			t.Errorf("%s accepted %v: %s", tc.tool, tc.args, out)
		}
		wantContains(t, out, tc.name)
		if len(api.asked) != 0 || !api.line.Start.IsZero() {
			t.Errorf("%s queried with %v", tc.tool, tc.args)
		}
	}
}

// Models often send an empty value for an argument they mean to leave out.
func TestUnsetValuesMeanTheDefault(t *testing.T) {
	api := &fakeAPI{}
	out, ok := call(t, connect(t, api), "traffic_over_time", map[string]any{
		"dimensions": nil, "units": "", "rank_by": "", "points": 0, "limit": 0,
		"start": "2026-03-10T11:00:00Z",
	})
	if !ok {
		t.Fatal(out)
	}
	q := api.line
	if q.Units != "l3bps" || q.LimitType != "avg" || q.Points != 60 || q.Limit != 10 || len(q.Dimensions) != 0 {
		t.Errorf("query = %+v", q)
	}
}

func TestUnsetValuesAreAcceptedByEveryTool(t *testing.T) {
	one := []string{"SrcAS"}
	cases := map[string][]map[string]any{
		"compare_traffic": {{"dimensions": one, "rank_by": "avg", "limit": 0}, {"dimensions": one, "rank_by": "", "units": ""}},
		"traffic_report":  {{"sections": nil, "units": ""}, {"sections": []string{}}},
		"top_traffic":     {{"dimensions": one, "truncate_v4": 0, "truncate_v6": 0}},
		"traffic_chart":   {{"dimensions": nil, "units": "", "limit": 0}},
		"explain_spike":   {{"units": ""}},
		"traffic_sankey":  {{"dimensions": []string{"SrcAS", "DstAS"}, "truncate_v4": 0, "units": "", "limit": 0}},
	}
	for tool, calls := range cases {
		for _, args := range calls {
			line := timeline(5, 10, 20, 30, 20, 10, 5)
			result, err := connect(t, &fakeAPI{lineResult: &line}).CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
			if err != nil || result.IsError {
				t.Errorf("%s refused %v: %v %+v", tool, args, err, result)
			}
		}
	}
}

func TestArgumentsMustBeAnObject(t *testing.T) {
	params := &mcp.CallToolParams{Name: "traffic_report", Arguments: json.RawMessage(`["units"]`)}
	result, err := connect(t, &fakeAPI{}).CallTool(context.Background(), params)
	if err == nil && !result.IsError {
		t.Errorf("accepted: %+v", result)
	}
}

// The library cannot fill defaults into arguments that are null.
func TestNullArgumentsMeanNone(t *testing.T) {
	for _, tool := range []string{"traffic_report", "explain_spike", "traffic_over_time"} {
		params := &mcp.CallToolParams{Name: tool, Arguments: json.RawMessage(`null`)}
		line := timeline(5, 10, 20, 30, 20, 10, 5)
		result, err := connect(t, &fakeAPI{lineResult: &line}).CallTool(context.Background(), params)
		if err != nil || result.IsError {
			t.Errorf("%s: %v %+v", tool, err, result)
		}
	}
}
