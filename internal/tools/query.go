package tools

import (
	"context"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
)

const (
	defaultUnits = "l3bps"
	defaultLimit = 10
	defaultRank  = "avg"
)

type queryInput struct {
	timeInput
	Filter     string `json:"filter,omitempty" jsonschema:"Akvorado filter, like: InIfBoundary = external AND SrcAS = AS64500 (see filter_help for the syntax)"`
	Units      string `json:"units,omitempty" jsonschema:"l3bps (default) or l2bps (bits/s), pps (packets/s), fps (flows/s), inl2% or outl2% (interface utilisation in whole percent, small shares show as 0)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"number of rows before the rest is grouped as Other (default 10)"`
	TruncateV4 int    `json:"truncate_v4,omitempty" jsonschema:"group IPv4 address dimensions by this prefix length"`
	TruncateV6 int    `json:"truncate_v6,omitempty" jsonschema:"group IPv6 address dimensions by this prefix length"`
}

func (in queryInput) query(now time.Time, dimensions []string) (akvorado.Query, error) {
	start, end, err := in.resolve(now)
	if err != nil {
		return akvorado.Query{}, err
	}
	query := akvorado.Query{
		Start:      start,
		End:        end,
		Dimensions: append([]string{}, dimensions...),
		Limit:      in.Limit,
		LimitType:  defaultRank,
		Filter:     in.Filter,
		TruncateV4: in.TruncateV4,
		TruncateV6: in.TruncateV6,
		Units:      in.Units,
	}
	if query.Limit == 0 {
		query.Limit = defaultLimit
	}
	return query, nil
}

// rankInput chooses the top rows, in the tools that leave that to the caller.
type rankInput struct {
	RankBy string `json:"rank_by,omitempty" jsonschema:"how to pick the top rows: avg (default), max or last"`
}

func (in rankInput) apply(query akvorado.Query) akvorado.Query {
	if in.RankBy != "" {
		query.LimitType = in.RankBy
	}
	return query
}

const reverseDirection = "reverse"

// reverse asks Akvorado how it mirrors the query, when both directions are
// wanted.
func (h handlers) reverse(ctx context.Context, query akvorado.Query, both bool) (akvorado.Reversed, error) {
	if !both {
		return akvorado.Reversed{}, nil
	}
	return h.api.Reverse(ctx, query.Dimensions, query.Filter)
}

// label pairs the values of a row with the names of the dimensions.
func label(dimensions, values []string) map[string]string {
	labelled := make(map[string]string, len(dimensions))
	for i, name := range dimensions {
		if i < len(values) {
			labelled[name] = values[i]
		}
	}
	return labelled
}
