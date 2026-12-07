package tools

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

// summaryPoints is the resolution used to find the 95th percentile and the
// peak of the total traffic.
const summaryPoints = 200

type rankingSpec struct {
	section    string
	name       string
	dimensions []string
}

var reportRankings = []rankingSpec{
	{"asns", "source_asns", []string{"SrcAS"}},
	{"asns", "destination_asns", []string{"DstAS"}},
	{"countries", "source_countries", []string{"SrcCountry"}},
	{"countries", "destination_countries", []string{"DstCountry"}},
	{"services", "protocols", []string{"Proto"}},
	{"services", "source_ports", []string{"Proto", "SrcPort"}},
	{"services", "destination_ports", []string{"Proto", "DstPort"}},
	{"addresses", "source_addresses", []string{"SrcAddr"}},
	{"addresses", "destination_addresses", []string{"DstAddr"}},
	{"interfaces", "input_interfaces", []string{"ExporterName", "InIfName"}},
	{"interfaces", "output_interfaces", []string{"ExporterName", "OutIfName"}},
	{"interfaces", "input_providers", []string{"InIfProvider"}},
	{"interfaces", "output_providers", []string{"OutIfProvider"}},
	{"exporters", "exporters", []string{"ExporterName"}},
}

// Addresses are left out unless asked for: they are personal data.
var defaultSections = []string{"asns", "countries", "services", "interfaces", "exporters"}

type reportInput struct {
	timeInput
	Sections        []string `json:"sections,omitempty" jsonschema:"any of asns, countries, services, interfaces, exporters, addresses (default: all but addresses)"`
	Filter          string   `json:"filter,omitempty" jsonschema:"Akvorado filter applied to the whole report, like InIfBoundary = external"`
	Units           string   `json:"units,omitempty" jsonschema:"l3bps (default), l2bps, pps or fps"`
	Limit           int      `json:"limit,omitempty" jsonschema:"entries per ranking (default 10)"`
	ComparePrevious bool     `json:"compare_previous,omitempty" jsonschema:"compare with the range of the same length right before (unlike traffic_over_time, which shifts by a fixed step): change per entry and new entries"`
	TruncateV4      int      `json:"truncate_v4,omitempty" jsonschema:"group IPv4 addresses by this prefix length"`
	TruncateV6      int      `json:"truncate_v6,omitempty" jsonschema:"group IPv6 addresses by this prefix length"`
}

type reportEntry struct {
	Rank     int               `json:"rank"`
	Values   map[string]string `json:"values"`
	Average  int64             `json:"average"`
	Readable string            `json:"readable"`
	Share    float64           `json:"share_percent"`
	// Previous and Change are absent when the entry was not listed before.
	Previous *int64 `json:"previous,omitempty"`
	Change   *int64 `json:"change,omitempty"`
	NewInTop bool   `json:"new_in_top,omitempty"`
	// key matches the values between the current and the previous range.
	key string
}

type reportRanking struct {
	Name    string        `json:"name"`
	Entries []reportEntry `json:"entries"`
	Other   float64       `json:"other_percent"`
}

type reportSummary struct {
	Average         int64     `json:"average"`
	Max             int64     `json:"max"`
	P95             int64     `json:"p95"`
	PeakAt          time.Time `json:"peak_at"`
	Readable        summary   `json:"readable"`
	PreviousAverage *int64    `json:"previous_average,omitempty"`
	ReadableChange  string    `json:"readable_change,omitempty"`
}

type reportOutput struct {
	Range    window          `json:"range"`
	Previous *window         `json:"previous_range,omitempty"`
	Units    string          `json:"units"`
	Summary  *reportSummary  `json:"summary,omitempty"`
	Rankings []reportRanking `json:"rankings"`
	Warnings []string        `json:"warnings,omitempty"`
}

// reportRequest is a validated report.
type reportRequest struct {
	current  akvorado.Query
	previous *akvorado.Query
	rankings []rankingSpec
	limit    int
	// maximum is the largest ranking the instance allows.
	maximum int
}

func (h handlers) trafficReport(ctx context.Context, in reportInput) (reportOutput, error) {
	request, warnings, err := h.reportRequest(ctx, in)
	if err != nil {
		return reportOutput{}, err
	}
	out := reportOutput{
		Range: window{request.current.Start, request.current.End},
		Units: request.current.Units,
	}
	if request.previous != nil {
		out.Previous = &window{request.previous.Start, request.previous.End}
	}
	summary, summaryWarnings, err := h.reportSummary(ctx, request)
	if err != nil {
		return reportOutput{}, err
	}
	out.Summary = summary
	results := inParallel(request.rankings,
		func(spec rankingSpec) rankingResult { return h.reportRanking(ctx, request, spec) },
		func(_ rankingSpec, err error) rankingResult { return rankingResult{err: err} })
	rankings, rankingWarnings, lastError := collectRankings(request.rankings, results)
	if lastError != nil && len(rankings) == 0 {
		return reportOutput{}, fmt.Errorf("every ranking failed or is empty: %w", lastError)
	}
	out.Rankings = rankings
	out.Warnings = slices.Concat(warnings, summaryWarnings, rankingWarnings)
	return out, nil
}

// collectRankings keeps the rankings that have entries and says what is wrong
// with the others.
func collectRankings(specs []rankingSpec, results []rankingResult) (kept []reportRanking, warnings []string, lastError error) {
	kept = []reportRanking{}
	for i, result := range results {
		name := specs[i].name
		switch {
		case result.err != nil:
			lastError = result.err
			warnings = append(warnings, fmt.Sprintf("%s failed: %v", name, result.err))
		case len(result.ranking.Entries) == 0:
			warnings = append(warnings, name+": no data, the range may be older than the retention, which is shortest for addresses and ports")
		default:
			kept = append(kept, result.ranking)
		}
		if result.previousErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: the previous range failed, so nothing is compared: %v", name, result.previousErr))
		}
		if result.previousMissing {
			warnings = append(warnings, name+": no data for the previous range, so nothing is compared")
		}
	}
	return kept, warnings, lastError
}

func (h handlers) reportRequest(ctx context.Context, in reportInput) (reportRequest, []string, error) {
	var request reportRequest
	query, err := queryInput{
		timeInput: in.timeInput, Filter: in.Filter, Units: in.Units, Limit: in.Limit,
		TruncateV4: in.TruncateV4, TruncateV6: in.TruncateV6,
	}.query(h.now(), nil)
	if err != nil {
		return request, nil, err
	}
	configuration, err := h.api.Configuration(ctx)
	if err != nil {
		return request, nil, err
	}
	if query.Limit > configuration.DimensionsLimit {
		return request, nil, fmt.Errorf("limit must be between 1 and %d", configuration.DimensionsLimit)
	}
	request = reportRequest{current: query, limit: query.Limit, maximum: configuration.DimensionsLimit}
	if in.ComparePrevious {
		previous := query
		length := query.End.Sub(query.Start)
		previous.Start, previous.End = query.Start.Add(-length), query.Start
		request.previous = &previous
	}
	var warnings []string
	request.rankings, warnings = available(chooseSections(in.Sections), configuration.Dimensions)
	return request, warnings, nil
}

// sectionNames lists the sections of the rankings, each once.
func sectionNames() []string {
	names := []string{}
	for _, spec := range reportRankings {
		names = append(names, spec.section)
	}
	return slices.Compact(names)
}

// chooseSections gives an empty list the same meaning as none.
func chooseSections(asked []string) []string {
	if len(asked) == 0 {
		return defaultSections
	}
	return asked
}

// available keeps the rankings of the sections whose dimensions the instance
// offers.
func available(sections, dimensions []string) (kept []rankingSpec, warnings []string) {
	for _, spec := range reportRankings {
		if !slices.Contains(sections, spec.section) {
			continue
		}
		missing := slices.IndexFunc(spec.dimensions, func(d string) bool { return !slices.Contains(dimensions, d) })
		if missing >= 0 {
			warnings = append(warnings, spec.name+" skipped: dimension "+spec.dimensions[missing]+" is not available on this server")
			continue
		}
		kept = append(kept, spec)
	}
	return kept, warnings
}
