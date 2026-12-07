package tools_test

import (
	"strings"
	"testing"
)

const consoleDoc = "# Web console\n\n## Visualize page\n\nGraphs.\n\n## Filter language\n\nUse `SrcAS = AS64500`.\n\n### Operators\n\n`IN`\n\n## Later\n\nUnrelated.\n"

func TestFilterHelpReturnsTheFilterSection(t *testing.T) {
	out, ok := call(t, connect(t, &fakeAPI{document: consoleDoc}), "filter_help", nil)
	if !ok {
		t.Fatal(out)
	}
	wantContains(t, out, "## Filter language", "SrcAS = AS64500", "### Operators", "InIfBoundary = external")
	if strings.Contains(out, "Unrelated") || strings.Contains(out, "Graphs.") {
		t.Errorf("other sections included: %s", out)
	}
}

func TestFilterHelpFallsBack(t *testing.T) {
	cases := map[string]struct {
		api  *fakeAPI
		want []string
	}{
		"no such section": {&fakeAPI{document: "# Renamed\n\nAll of it."}, []string{"All of it.", "InIfBoundary = external"}},
		"no documentation": {&fakeAPI{documentErr: "HTTP 404: Document not found."},
			[]string{"InIfBoundary = external", "Document not found"}},
	}
	for name, tc := range cases {
		out, ok := call(t, connect(t, tc.api), "filter_help", nil)
		if !ok {
			t.Fatalf("%s: %s", name, out)
		}
		wantContains(t, out, tc.want...)
	}
}
