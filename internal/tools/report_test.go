package tools_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

var reportDimensions = []string{
	"SrcAS", "DstAS", "SrcCountry", "DstCountry", "Proto", "SrcPort", "DstPort",
	"SrcAddr", "DstAddr", "ExporterName", "InIfName", "OutIfName", "InIfProvider", "OutIfProvider",
}

type report struct {
	Summary *struct {
		Average  int64  `json:"average"`
		P95      int64  `json:"p95"`
		Previous *int64 `json:"previous_average"`
	} `json:"summary"`
	Rankings []struct {
		Name    string  `json:"name"`
		Other   float64 `json:"other_percent"`
		Entries []struct {
			Rank    int               `json:"rank"`
			Values  map[string]string `json:"values"`
			Average int64             `json:"average"`
			Share   float64           `json:"share_percent"`
			Change  *int64            `json:"change"`
			New     bool              `json:"new_in_top"`
		} `json:"entries"`
	} `json:"rankings"`
	Warnings []string `json:"warnings"`
}

func runReport(t *testing.T, api *fakeAPI, args map[string]any) report {
	t.Helper()
	out, ok := call(t, connect(t, api), "traffic_report", args)
	if !ok {
		t.Fatal(out)
	}
	var r report
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r report) names() string {
	names := []string{}
	for _, ranking := range r.Rankings {
		names = append(names, ranking.Name)
	}
	return strings.Join(names, " ")
}

// rows builds a result for a query, one row per name, repeated over the
// dimensions.
func rows(q akvorado.TableQuery, values ...any) akvorado.Table {
	out := akvorado.Table{}
	for i := 0; i < len(values); i += 2 {
		row := make([]string, len(q.Dimensions))
		for d := range row {
			row[d] = values[i].(string)
		}
		out.Rows = append(out.Rows, row)
		out.Xps = append(out.Xps, int64(values[i+1].(int)))
		out.Axis = append(out.Axis, 1)
	}
	return out
}

func simple(q akvorado.TableQuery) (akvorado.Table, error) {
	return rows(q, "small", 100, "big", 600, "Other", 300), nil
}

func TestReportDefaultSections(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: simple}
	r := runReport(t, api, nil)
	want := "source_asns destination_asns source_countries destination_countries " +
		"protocols source_ports destination_ports input_interfaces output_interfaces " +
		"input_providers output_providers exporters"
	if got := r.names(); got != want {
		t.Errorf("rankings = %q", got)
	}
	// Addresses are personal data: only on request.
	for _, q := range api.asked {
		if slices.Contains(q.Dimensions, "SrcAddr") || slices.Contains(q.Dimensions, "DstAddr") {
			t.Errorf("addresses queried: %v", q.Dimensions)
		}
		if q.Limit != 10 || !q.End.Equal(now) || !q.Start.Equal(now.Add(-time.Hour)) {
			t.Errorf("query = %+v", q.Query)
		}
	}
	if r.Summary == nil || r.Summary.Average != 4 || r.Summary.P95 != 9 || r.Summary.Previous != nil {
		t.Errorf("summary = %+v", r.Summary)
	}
}

func TestReportRanksAndShares(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: simple}
	r := runReport(t, api, map[string]any{"sections": []string{"asns"}})
	if r.names() != "source_asns destination_asns" {
		t.Fatalf("rankings = %q", r.names())
	}
	first := r.Rankings[0]
	if len(first.Entries) != 2 || first.Other != 30 {
		t.Fatalf("ranking = %+v", first)
	}
	top := first.Entries[0]
	if top.Rank != 1 || top.Values["SrcAS"] != "big" || top.Average != 600 || top.Share != 60 || top.Change != nil || top.New {
		t.Errorf("entry = %+v", top)
	}
}

// With several dimensions Akvorado can list more rows than asked for: those
// beyond the limit belong to the rest.
func TestReportAppliesLimit(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: simple}
	r := runReport(t, api, map[string]any{"sections": []string{"asns"}, "limit": 1})
	if first := r.Rankings[0]; len(first.Entries) != 1 || first.Other != 40 {
		t.Errorf("ranking = %+v", first)
	}
}

func TestReportComparesWithPreviousRange(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: func(q akvorado.TableQuery) (akvorado.Table, error) {
		if q.End.Equal(now) {
			return rows(q, "grew", 600, "newcomer", 300), nil
		}
		if !q.End.Equal(now.Add(-time.Hour)) || q.Limit != 50 {
			return akvorado.Table{}, errors.New("unexpected previous query")
		}
		return rows(q, "other-leader", 900, "grew", 200, "newcomer", 10), nil
	}}
	r := runReport(t, api, map[string]any{"sections": []string{"asns"}, "limit": 2, "compare_previous": true})
	grew, newcomer := r.Rankings[0].Entries[0], r.Rankings[0].Entries[1]
	if grew.Change == nil || *grew.Change != 400 || grew.New {
		t.Errorf("grew = %+v", grew)
	}
	// Third before, so new in a top 2.
	if newcomer.Change == nil || *newcomer.Change != 290 || !newcomer.New {
		t.Errorf("newcomer = %+v", newcomer)
	}
	if r.Summary.Previous == nil {
		t.Errorf("summary lacks the previous average: %+v", r.Summary)
	}
}

func TestReportKeepsGoingWhenARankingFails(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: func(q akvorado.TableQuery) (akvorado.Table, error) {
		if q.Dimensions[0] == "DstAS" {
			return akvorado.Table{}, errors.New("HTTP 500: Unable to query database.")
		}
		return simple(q)
	}}
	r := runReport(t, api, map[string]any{"sections": []string{"asns"}})
	if r.names() != "source_asns" || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "destination_asns") {
		t.Errorf("rankings = %q, warnings = %v", r.names(), r.Warnings)
	}
}

func TestReportSkipsUnavailableDimensions(t *testing.T) {
	api := &fakeAPI{dimensions: []string{"SrcAS"}, respond: simple}
	r := runReport(t, api, map[string]any{"sections": []string{"asns"}})
	if r.names() != "source_asns" || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "DstAS") {
		t.Errorf("rankings = %q, warnings = %v", r.names(), r.Warnings)
	}
}

func TestReportWarnsAboutEmptyRanking(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: func(akvorado.TableQuery) (akvorado.Table, error) {
		return akvorado.Table{}, nil
	}}
	r := runReport(t, api, map[string]any{"sections": []string{"exporters"}})
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "no data") {
		t.Errorf("warnings = %v", r.Warnings)
	}
}

func TestReportShortensAddresses(t *testing.T) {
	api := &fakeAPI{dimensions: reportDimensions, respond: simple}
	runReport(t, api, map[string]any{"sections": []string{"addresses"}, "truncate_v4": 24, "truncate_v6": 48})
	if len(api.asked) != 2 || api.asked[0].TruncateV4 != 24 || api.asked[0].TruncateV6 != 48 {
		t.Errorf("queries = %+v", api.asked)
	}
}

func TestReportRejects(t *testing.T) {
	cases := map[string]map[string]any{
		"/properties/sections": {"sections": []string{"weather"}},
		"/properties/units":    {"units": "inl2%"},
		"limit":                {"limit": 51},
		"every ranking":        {"sections": []string{"asns"}},
	}
	for want, args := range cases {
		api := &fakeAPI{dimensions: reportDimensions, respond: func(akvorado.TableQuery) (akvorado.Table, error) {
			return akvorado.Table{}, errors.New("database down")
		}}
		out, ok := call(t, connect(t, api), "traffic_report", args)
		if ok {
			t.Errorf("%v succeeded: %s", args, out)
		}
		wantContains(t, out, want)
	}
}
