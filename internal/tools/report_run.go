package tools

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"math"
	"runtime/debug"
	"slices"
	"strings"
	"sync"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

// parallelRankings bounds the load one tool call puts on ClickHouse.
const parallelRankings = 4

type rankingResult struct {
	ranking         reportRanking
	previousMissing bool
	previousErr     error
	err             error
}

// inParallel runs a few queries at a time and keeps the order of the results. A
// panic in a goroutine would end the process, so it becomes the item's failure.
func inParallel[T, R any](items []T, run func(T) R, failed func(T, error) R) []R {
	results := make([]R, len(items))
	slots := make(chan struct{}, parallelRankings)
	var running sync.WaitGroup
	for i, item := range items {
		slots <- struct{}{}
		running.Go(func() {
			defer func() { <-slots }()
			defer func() {
				if cause := recover(); cause != nil {
					slog.Error("panic", "cause", cause, "stack", string(debug.Stack()))
					results[i] = failed(item, ErrInternal)
				}
			}()
			results[i] = run(item)
		})
	}
	running.Wait()
	return results
}

func (h handlers) reportRanking(ctx context.Context, request reportRequest, spec rankingSpec) rankingResult {
	query := request.current
	query.Dimensions = spec.dimensions
	now, err := h.ranking(ctx, query)
	if err != nil {
		return rankingResult{err: err}
	}
	result := rankingResult{ranking: topEntries(spec, now, request)}
	if request.previous == nil || len(result.ranking.Entries) == 0 {
		return result
	}
	previous := *request.previous
	previous.Dimensions = spec.dimensions
	// A longer list, to tell what an entry carried even if it ranked lower.
	previous.Limit = request.maximum
	before, err := h.ranking(ctx, previous)
	switch {
	case err != nil:
		result.previousErr = err
	case before.total == 0:
		result.previousMissing = true
	default:
		compareEntries(result.ranking.Entries, before, request.limit)
	}
	return result
}

type rankedRow struct {
	key   string
	value int64
}

// largestFirst orders the rows of a ranking, by name when the traffic is equal.
func largestFirst(rows map[string]int64) []rankedRow {
	out := make([]rankedRow, 0, len(rows))
	for key, value := range rows {
		out = append(out, rankedRow{key, value})
	}
	slices.SortFunc(out, func(a, b rankedRow) int {
		return cmp.Or(cmp.Compare(b.value, a.value), cmp.Compare(a.key, b.key))
	})
	return out
}

func topEntries(spec rankingSpec, now ranked, request reportRequest) reportRanking {
	ranking := reportRanking{Name: spec.name, Entries: []reportEntry{}}
	if now.total == 0 {
		return ranking
	}
	rows := largestFirst(now.rows)
	listed := int64(0)
	for i, row := range rows[:min(request.limit, len(rows))] {
		listed += row.value
		ranking.Entries = append(ranking.Entries, reportEntry{
			key:      row.key,
			Rank:     i + 1,
			Values:   label(spec.dimensions, strings.Split(row.key, rowSeparator)),
			Average:  row.value,
			Readable: readable(row.value, request.current.Units),
			Share:    percent(row.value, now.total),
		})
	}
	ranking.Other = percent(now.total-listed, now.total)
	return ranking
}

// compareEntries adds what each entry carried before. An entry is new when it
// was not among as many top rows then.
func compareEntries(entries []reportEntry, before ranked, limit int) {
	ranks := map[string]int{}
	for i, row := range largestFirst(before.rows) {
		ranks[row.key] = i + 1
	}
	for i := range entries {
		rank, listed := ranks[entries[i].key]
		entries[i].NewInTop = !listed || rank > limit
		if listed {
			previous := before.rows[entries[i].key]
			change := entries[i].Average - previous
			entries[i].Previous, entries[i].Change = &previous, &change
		}
	}
}

// percent is the share of part in total, with one decimal.
func percent(part, total int64) float64 {
	return math.Round(float64(part)/float64(total)*1000) / 10
}

// reportSummary describes the total traffic, with warnings about what is
// missing from it. It is nil when there is no data.
func (h handlers) reportSummary(ctx context.Context, request reportRequest) (*reportSummary, []string, error) {
	current, err := h.totals(ctx, request.current)
	if err != nil {
		return nil, nil, err
	}
	if current == nil {
		return nil, []string{"no data for the summary in this range"}, nil
	}
	out := &reportSummary{
		Average: current.Average, Max: current.Max, P95: current.P95,
		PeakAt: current.PeakAt, Readable: current.Readable,
	}
	if request.previous == nil {
		return out, nil, nil
	}
	before, err := h.totals(ctx, *request.previous)
	switch {
	case err != nil:
		return out, []string{fmt.Sprintf("the summary of the previous range failed: %v", err)}, nil
	// The console fills a range without data with zeros.
	case before == nil || before.Max == 0:
		return out, []string{"no data for the summary of the previous range: it may be older than the retention"}, nil
	}
	out.PreviousAverage = &before.Average
	out.ReadableChange = signed(current.Average-before.Average, request.current.Units)
	return out, nil, nil
}

func (h handlers) totals(ctx context.Context, query akvorado.Query) (*series, error) {
	query.Dimensions = []string{}
	line, err := h.api.Line(ctx, akvorado.LineQuery{Query: query, Points: summaryPoints})
	if err != nil {
		return nil, err
	}
	if len(line.Rows) == 0 {
		return nil, nil
	}
	total := summarise(line, 0, nil, query.Units)
	return &total, nil
}
