package akvorado

import (
	"slices"
	"time"
)

// Configuration is the part of the console configuration needed to build
// queries.
type Configuration struct {
	Version         string   `json:"version"`
	Dimensions      []string `json:"dimensions"`
	Truncatable     []string `json:"truncatable"`
	DimensionsLimit int      `json:"dimensionsLimit"`
}

// Query holds the fields shared by the graph endpoints.
type Query struct {
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	Dimensions []string  `json:"dimensions"`
	Limit      int       `json:"limit"`
	LimitType  string    `json:"limitType,omitempty"`
	Filter     string    `json:"filter"`
	TruncateV4 int       `json:"truncate-v4,omitempty"`
	TruncateV6 int       `json:"truncate-v6,omitempty"`
	Units      string    `json:"units"`
}

// TableQuery asks for one average rate per combination of dimension values.
type TableQuery struct {
	Query
	Bidirectional bool
}

// Table holds those averages, one per row.
type Table struct {
	Rows [][]string
	Xps  []int64
	Axis []int
}

// LineQuery is the input of /graph/line.
type LineQuery struct {
	Query
	Points         int  `json:"points"`
	Bidirectional  bool `json:"bidirectional"`
	PreviousPeriod bool `json:"previous-period"`
}

// Line is the answer of /graph/line. All slices but Time are indexed by row.
type Line struct {
	Time    []time.Time `json:"t"`
	Rows    [][]string  `json:"rows"`
	Points  [][]int64   `json:"points"`
	Axis    []int       `json:"axis"`
	Average []int64     `json:"average"`
	Min     []int64     `json:"min"`
	Max     []int64     `json:"max"`
	Last    []int64     `json:"last"`
	P95     []int64     `json:"95th"`
}

// consistent tells whether every series is complete.
func (l Line) consistent() bool {
	rows := len(l.Rows)
	for _, length := range []int{
		len(l.Points), len(l.Axis), len(l.Average),
		len(l.Min), len(l.Max), len(l.Last), len(l.P95),
	} {
		if length != rows {
			return false
		}
	}
	return !slices.ContainsFunc(l.Points, func(p []int64) bool {
		return len(p) != len(l.Time) || len(p) == 0
	})
}

// Reversed holds dimensions and a filter, as sent to and returned by
// /graph/reverse.
type Reversed struct {
	Dimensions []string `json:"dimensions"`
	Filter     string   `json:"filter"`
}

// FilterValidation is the answer of /filter/validate. Message is "ok" for a
// valid filter.
type FilterValidation struct {
	Message string `json:"message"`
	Parsed  string `json:"parsed,omitempty"`
}

// CompleteQuery is the input of /filter/complete. What is "column", "operator"
// or "value".
type CompleteQuery struct {
	What     string `json:"what"`
	Column   string `json:"column,omitempty"`
	Operator string `json:"operator,omitempty"`
	Prefix   string `json:"prefix,omitempty"`
}

// Completion is one proposal for a filter. Quoted values have to be put between
// double quotes in the filter.
type Completion struct {
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	Quoted bool   `json:"quoted"`
}
