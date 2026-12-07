package tools

import (
	"context"
	"strings"
)

const (
	filterDocument = "console"
	filterHeading  = "## Filter language"
)

// filterExamples complement the documentation, and replace it when the console
// does not serve it.
const filterExamples = `InIfBoundary = external
SrcAS = AS64500
SrcAS IN (AS64500, AS64501)
DstAddr << 192.0.2.0/24
Proto = "UDP" AND SrcPort = 123
InIfName = "xe-0/0/0" AND ExporterName = "router1"
(SrcCountry = "DE" OR DstCountry = "DE") AND EType = IPv6`

type helpOutput struct {
	Documentation string `json:"documentation,omitempty"`
	Examples      string `json:"examples"`
	// Note tells why the documentation is missing.
	Note string `json:"note,omitempty"`
}

func (h handlers) filterHelp(ctx context.Context, _ noInput) (helpOutput, error) {
	document, err := h.api.Document(ctx, filterDocument)
	if err != nil {
		return helpOutput{Examples: filterExamples, Note: "documentation unavailable: " + err.Error()}, nil
	}
	return helpOutput{Documentation: section(document, filterHeading), Examples: filterExamples}, nil
}

// section returns the part of a Markdown document under a second-level heading,
// or the whole document when there is no such heading.
func section(document, heading string) string {
	start := strings.Index(document, heading+"\n")
	if start < 0 {
		return document
	}
	end := strings.Index(document[start+len(heading):], "\n## ")
	if end < 0 {
		return document[start:]
	}
	return document[start : start+len(heading)+end]
}
