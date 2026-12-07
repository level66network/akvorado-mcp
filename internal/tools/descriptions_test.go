package tools_test

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// A model with several servers has to tell these tools from those of a metrics
// or inventory system.
func TestDataToolsNameTheirSource(t *testing.T) {
	listed, err := connect(t, &fakeAPI{}).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	filterHelpers := []string{"filter_help", "validate_filter", "complete_filter"}
	checked := 0
	for _, tool := range listed.Tools {
		if slices.Contains(filterHelpers, tool.Name) {
			continue
		}
		checked++
		if !strings.Contains(tool.Description, "network flow data (Akvorado)") {
			t.Errorf("%s: %q does not name the data source", tool.Name, tool.Description)
		}
	}
	if checked != 7 {
		t.Errorf("checked %d tools", checked)
	}
}
