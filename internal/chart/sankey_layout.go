package chart

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

const (
	columnWidth = 280
	barWidth    = 16
	// labelRoom is kept free to the right of every column.
	labelRoom = 250
	// minSlot is the height of a label: bars never sit closer than that.
	minSlot = 16
	slotGap = 10
	// flowHeight is what all paths together take up in one column.
	flowHeight = 420
	headerSize = 80
	emptyName  = "(empty)"
	otherPath  = -1
)

// Flow is one path through the columns of a Sankey diagram.
type Flow struct {
	Path  []string
	Value int64
	// Other marks the path standing for everything not listed.
	Other bool
}

// SankeySpec describes a Sankey diagram. Every path has one value per column.
type SankeySpec struct {
	Title   string
	Columns []string
	Flows   []Flow
	// Format renders the value of a bar.
	Format func(float64) string
}

type sankeyBar struct {
	column       int
	name         string
	value        int64
	other        bool
	x, y, height int
}

// sankeyBand connects the bars from and to. colour is otherPath or the position
// of the path's first bar.
type sankeyBand struct {
	from, to                   int
	fromY, toY, height, colour int
}

type sankeyLayout struct {
	width, height int
	bars          []sankeyBar
	bands         []sankeyBand
}

type barKey struct {
	column int
	name   string
	other  bool
}

func layoutSankey(spec SankeySpec) (sankeyLayout, error) {
	flows, err := drawable(spec)
	if err != nil {
		return sankeyLayout{}, err
	}
	columns := len(spec.Columns)
	bars := collectBars(flows, columns)
	most, total := 0, int64(0)
	for _, column := range bars {
		most = max(most, len(column))
	}
	for _, f := range flows {
		total += f.Value
	}
	out := sankeyLayout{
		width:  max(width, columnWidth*columns),
		height: headerSize + flowHeight + most*(minSlot+slotGap) + padding,
	}
	scale := flowHeight / float64(total)
	index := map[barKey]int{}
	for i, column := range bars {
		x := padding + i*(out.width-2*padding-barWidth-labelRoom)/(columns-1)
		y := headerSize
		for _, b := range column {
			b.x, b.height = x, scaled(b.value, scale)
			slot := max(b.height, minSlot)
			b.y = y + (slot-b.height)/2
			y += slot + slotGap
			index[barKey{b.column, b.name, b.other}] = len(out.bars)
			out.bars = append(out.bars, b)
		}
	}
	out.bands = connect(out.bars, index, flows, scale)
	return out, nil
}

// drawable returns the paths that have something to show, with empty values
// named.
func drawable(spec SankeySpec) ([]Flow, error) {
	if len(spec.Columns) < 2 {
		return nil, errors.New("a Sankey diagram needs at least two columns")
	}
	out := []Flow{}
	for _, f := range spec.Flows {
		if len(f.Path) != len(spec.Columns) {
			return nil, fmt.Errorf("path %q has %d values for %d columns", f.Path, len(f.Path), len(spec.Columns))
		}
		if f.Value <= 0 {
			continue
		}
		path := slices.Clone(f.Path)
		for i := range path {
			path[i] = cmp.Or(path[i], emptyName)
		}
		out = append(out, Flow{Path: path, Value: f.Value, Other: f.Other})
	}
	if len(out) == 0 {
		return nil, errors.New("nothing to draw")
	}
	return out, nil
}

// collectBars sums the paths into the bars of each column, largest first and
// Other last.
func collectBars(flows []Flow, columns int) [][]sankeyBar {
	out := make([][]sankeyBar, columns)
	for i := range out {
		sums := map[barKey]int64{}
		for _, f := range flows {
			sums[barKey{i, f.Path[i], f.Other}] += f.Value
		}
		for key, value := range sums {
			out[i] = append(out[i], sankeyBar{column: i, name: key.name, other: key.other, value: value})
		}
		slices.SortFunc(out[i], func(a, b sankeyBar) int {
			return cmp.Or(rank(a.other)-rank(b.other), cmp.Compare(b.value, a.value), cmp.Compare(a.name, b.name))
		})
	}
	return out
}

func rank(other bool) int {
	if other {
		return 1
	}
	return 0
}

func scaled(value int64, scale float64) int {
	return max(1, int(math.Round(float64(value)*scale)))
}

// connect draws one band per path and pair of neighbouring columns. Bars are
// filled in the order of the bars at the other end, so that bands cross less.
func connect(bars []sankeyBar, index map[barKey]int, flows []Flow, scale float64) []sankeyBand {
	ends := func(f Flow, column int) int { return index[barKey{column, f.Path[column], f.Other}] }
	columns := len(flows[0].Path)
	out := []sankeyBand{}
	for left := range columns - 1 {
		order := slices.Clone(flows)
		slices.SortStableFunc(order, func(a, b Flow) int {
			return cmp.Or(ends(a, left)-ends(b, left), ends(a, left+1)-ends(b, left+1))
		})
		fromUsed, toUsed := map[int]int64{}, map[int]int64{}
		// Sorted by source first, each target is filled from top to bottom too.
		for _, f := range order {
			from, to := ends(f, left), ends(f, left+1)
			band := sankeyBand{
				from: from, to: to,
				fromY:  bars[from].y + int(math.Round(float64(fromUsed[from])*scale)),
				toY:    bars[to].y + int(math.Round(float64(toUsed[to])*scale)),
				height: scaled(f.Value, scale),
				colour: otherPath,
			}
			if !f.Other {
				band.colour = ends(f, 0)
			}
			fromUsed[from] += f.Value
			toUsed[to] += f.Value
			out = append(out, band)
		}
	}
	return out
}
