package tools_test

import "testing"

func TestTopTrafficBothDirections(t *testing.T) {
	api := &fakeAPI{}
	out, ok := call(t, connect(t, api), "top_traffic", map[string]any{
		"dimensions": []string{"SrcAS"}, "filter": "InIfBoundary = external", "both_directions": true,
	})
	if !ok {
		t.Fatal(out)
	}
	if !api.table.Bidirectional {
		t.Errorf("query = %+v", api.table)
	}
	wantContains(t, out,
		`"reverse_filter":"OutIfBoundary = external"`,
		`{"average":900,"readable":"900 bit/s","values":{"SrcAS":"64500: Example"}}`,
		`{"average":400,"direction":"reverse","readable":"400 bit/s","values":{"DstAS":"64500: Example"}}`)
}

func TestTrafficOverTimeBothDirections(t *testing.T) {
	api := &fakeAPI{}
	out, ok := call(t, connect(t, api), "traffic_over_time", map[string]any{
		"dimensions": []string{"SrcAS"}, "both_directions": true, "compare_previous": true,
	})
	if !ok {
		t.Fatal(out)
	}
	if !api.line.Bidirectional {
		t.Errorf("query = %+v", api.line)
	}
	wantContains(t, out,
		`"values":{"DstAS":"64500: Example"}`,
		`"direction":"reverse"`,
		`"previous_period":true`,
		`"readable":{"average":"3 bit/s","max":"4 bit/s","p95":"4 bit/s"}`)
}
