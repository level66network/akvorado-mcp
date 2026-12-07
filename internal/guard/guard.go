// Package guard restricts what can be queried through an Akvorado API.
package guard

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/tools"
)

// Limits are the operator's restrictions. The zero value restricts nothing.
type Limits struct {
	// Hidden lists dimensions that cannot be grouped or filtered by.
	Hidden []string
	// MaxRange is the longest time range of one query.
	MaxRange time.Duration
}

var (
	word = regexp.MustCompile(`[A-Za-z0-9_]+`)
	// columnName is what a column name looks like, if it is one.
	columnName = regexp.MustCompile(`^[A-Za-z0-9]*$`)
)

// recheck is how long a successful check of the hidden names stays valid.
const recheck = time.Minute

type guarded struct {
	tools.API
	limits Limits
	names  *checked
}

// checked remembers when the hidden names were last found to exist.
type checked struct {
	mu sync.Mutex
	at time.Time
}

func (c *checked) fresh() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Since(c.at) < recheck
}

func (c *checked) passed() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = time.Now()
}

// New applies the limits to an API.
func New(api tools.API, limits Limits) tools.API {
	if len(limits.Hidden) == 0 && limits.MaxRange == 0 {
		return api
	}
	return guarded{API: api, limits: limits, names: &checked{}}
}

func (g guarded) hidden(name string) bool {
	return slices.ContainsFunc(g.limits.Hidden, func(h string) bool { return strings.EqualFold(h, name) })
}

// known fails when a hidden name matches no dimension, as a typo would leave
// the intended column open.
func (g guarded) known(ctx context.Context) error {
	if len(g.limits.Hidden) == 0 || g.names.fresh() {
		return nil
	}
	configuration, err := g.API.Configuration(ctx)
	if err != nil {
		return err
	}
	for _, name := range g.limits.Hidden {
		if !slices.ContainsFunc(configuration.Dimensions, func(d string) bool { return strings.EqualFold(d, name) }) {
			return fmt.Errorf("hidden dimension %q does not exist on this instance: fix the server configuration", name)
		}
	}
	g.names.passed()
	return nil
}

// allowed checks the names of dimensions and every word of a filter. Matching
// words inside quoted values too errs on the side of refusing.
func (g guarded) allowed(ctx context.Context, dimensions []string, filter string) error {
	if err := g.known(ctx); err != nil {
		return err
	}
	if len(g.limits.Hidden) == 0 {
		return nil
	}
	// Other spellings of a name must not get past the comparison below.
	for _, name := range dimensions {
		if !columnName.MatchString(name) {
			return fmt.Errorf("%q is not a column name", name)
		}
	}
	// Akvorado lowercases letters before matching them, which turns some
	// non-ASCII letters into ASCII ones.
	for _, name := range slices.Concat(dimensions, word.FindAllString(strings.ToLower(filter), -1)) {
		if g.hidden(name) {
			return fmt.Errorf("%s is hidden on this server and cannot be queried or filtered on", name)
		}
	}
	return nil
}

// query checks one graph query, including the opposite direction if asked for.
func (g guarded) query(ctx context.Context, query akvorado.Query, bidirectional bool) error {
	if span := query.End.Sub(query.Start); g.limits.MaxRange > 0 && span > g.limits.MaxRange {
		return fmt.Errorf("time range too long: this server allows at most %s per query", g.limits.MaxRange)
	}
	if err := g.allowed(ctx, query.Dimensions, query.Filter); err != nil {
		return err
	}
	if !bidirectional || len(g.limits.Hidden) == 0 {
		return nil
	}
	_, err := g.Reverse(ctx, query.Dimensions, query.Filter)
	return err
}

func (g guarded) Configuration(ctx context.Context) (akvorado.Configuration, error) {
	configuration, err := g.API.Configuration(ctx)
	if err != nil {
		return configuration, err
	}
	visible := func(names []string) []string {
		return slices.DeleteFunc(slices.Clone(names), g.hidden)
	}
	configuration.Dimensions = visible(configuration.Dimensions)
	configuration.Truncatable = visible(configuration.Truncatable)
	return configuration, nil
}

func (g guarded) Exporters(ctx context.Context) ([]string, error) {
	if g.hidden("ExporterName") {
		return []string{}, nil
	}
	return g.API.Exporters(ctx)
}

func (g guarded) Averages(ctx context.Context, query akvorado.TableQuery) (akvorado.Table, error) {
	if err := g.query(ctx, query.Query, query.Bidirectional); err != nil {
		return akvorado.Table{}, err
	}
	return g.API.Averages(ctx, query)
}

func (g guarded) Line(ctx context.Context, query akvorado.LineQuery) (akvorado.Line, error) {
	if err := g.query(ctx, query.Query, query.Bidirectional); err != nil {
		return akvorado.Line{}, err
	}
	return g.API.Line(ctx, query)
}

func (g guarded) Reverse(ctx context.Context, dimensions []string, filter string) (akvorado.Reversed, error) {
	if err := g.allowed(ctx, dimensions, filter); err != nil {
		return akvorado.Reversed{}, err
	}
	reversed, err := g.API.Reverse(ctx, dimensions, filter)
	if err != nil {
		return reversed, err
	}
	if err := g.allowed(ctx, reversed.Dimensions, reversed.Filter); err != nil {
		return akvorado.Reversed{}, err
	}
	return reversed, nil
}

func (g guarded) ValidateFilter(ctx context.Context, filter string) (akvorado.FilterValidation, error) {
	if err := g.allowed(ctx, nil, filter); err != nil {
		return akvorado.FilterValidation{}, err
	}
	return g.API.ValidateFilter(ctx, filter)
}

func (g guarded) CompleteFilter(ctx context.Context, query akvorado.CompleteQuery) ([]akvorado.Completion, error) {
	if err := g.allowed(ctx, []string{query.Column}, ""); err != nil {
		return nil, err
	}
	completions, err := g.API.CompleteFilter(ctx, query)
	if err != nil {
		return nil, err
	}
	// Column names are suggested when completing values too.
	return slices.DeleteFunc(completions, func(c akvorado.Completion) bool { return g.hidden(c.Label) }), nil
}
