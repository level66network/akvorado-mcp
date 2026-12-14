package chart

import (
	"bytes"
	"fmt"

	"github.com/go-analyze/charts"
	"github.com/go-analyze/charts/chartdraw"
	"github.com/go-analyze/charts/chartdraw/drawing"
)

const (
	maxBarName  = 40
	bandOpacity = 115
	backOpacity = 210
	titleSize   = 14
	headingSize = 11
	labelSize   = 9
	labelSpace  = 6
	titleLine   = 30
	headingLine = 62
)

// RenderSankey draws the diagram as a PNG image.
func RenderSankey(spec SankeySpec) ([]byte, error) {
	l, err := layoutSankey(spec)
	if err != nil {
		return nil, err
	}
	r := chartdraw.PNG(l.width, l.height)
	r.SetFont(charts.GetDefaultFont())
	fill(r, 0, 0, l.width, l.height, paperColor)
	for _, band := range l.bands {
		drawBand(r, l.bars, band)
	}
	for i, bar := range l.bars {
		fill(r, bar.x, bar.y, barWidth, bar.height, barFill(i, bar))
	}
	drawHeadings(r, spec, l.bars)
	for _, bar := range l.bars {
		drawLabel(r, spec, bar)
	}
	out := &bytes.Buffer{}
	if err := r.Save(out); err != nil {
		return nil, fmt.Errorf("drawing Sankey diagram: %w", err)
	}
	return out.Bytes(), nil
}

// barFill colours the first column, whose colours the bands carry on. Its bars
// come first, so the position of one is its place in the column.
func barFill(position int, bar sankeyBar) drawing.Color {
	switch {
	case bar.other:
		return otherColor
	case bar.column > 0:
		return barColor
	}
	return seriesColor(position)
}

func fill(r chartdraw.Renderer, x, y, w, h int, c drawing.Color) {
	r.SetFillColor(c)
	r.MoveTo(x, y)
	r.LineTo(x+w, y)
	r.LineTo(x+w, y+h)
	r.LineTo(x, y+h)
	r.Close()
	r.Fill()
}

// drawBand fills the space between two S-curves. The renderer has no cubic
// curves, so each is made of two quadratic ones.
func drawBand(r chartdraw.Renderer, bars []sankeyBar, band sankeyBand) {
	c := otherColor
	if band.colour != otherPath {
		c = seriesColor(band.colour)
	}
	x0, x1 := bars[band.from].x+barWidth, bars[band.to].x
	y0, y1, h := band.fromY, band.toY, band.height
	mx, q := (x0+x1)/2, (x1-x0)/4
	r.SetFillColor(faded(c, bandOpacity))
	r.MoveTo(x0, y0)
	r.QuadCurveTo(x0+q, y0, mx, (y0+y1)/2)
	r.QuadCurveTo(x1-q, y1, x1, y1)
	r.LineTo(x1, y1+h)
	r.QuadCurveTo(x1-q, y1+h, mx, (y0+y1)/2+h)
	r.QuadCurveTo(x0+q, y0+h, x0, y0+h)
	r.Close()
	r.Fill()
}

func text(r chartdraw.Renderer, body string, x, y int, size float64, c drawing.Color) {
	r.SetFontSize(size)
	r.SetFontColor(c)
	r.Text(body, x, y)
}

// drawHeadings writes the title and names each column above its bars.
func drawHeadings(r chartdraw.Renderer, spec SankeySpec, bars []sankeyBar) {
	text(r, spec.Title, padding, titleLine, titleSize, inkColor)
	// Bars come column by column. Text drawn twice on one spot looks smeared.
	for i, bar := range bars {
		if i == 0 || bar.column != bars[i-1].column {
			text(r, spec.Columns[bar.column], bar.x, headingLine, headingSize, mutedColor)
		}
	}
}

// shortenMiddle keeps the start and the end of a name, as names that start
// alike often differ only at their end.
func shortenMiddle(name string, limit int) string {
	runes := []rune(name)
	if len(runes) <= limit {
		return name
	}
	tail := (limit - 1) / 2
	return string(runes[:limit-1-tail]) + "…" + string(runes[len(runes)-tail:])
}

// fitLabel shortens the name until it fits, with the value, beside a bar.
func fitLabel(r chartdraw.Renderer, name, value string) string {
	r.SetFontSize(labelSize)
	for limit := maxBarName; ; limit-- {
		body := shortenMiddle(name, limit) + "  " + value
		if limit == 1 || r.MeasureText(body).Width() <= labelRoom-2*labelSpace {
			return body
		}
	}
}

// drawLabel names a bar, to its right.
func drawLabel(r chartdraw.Renderer, spec SankeySpec, bar sankeyBar) {
	body := fitLabel(r, bar.name, spec.Format(float64(bar.value)))
	box := r.MeasureText(body)
	x, middle := bar.x+barWidth+labelSpace, bar.y+bar.height/2
	fill(r, x-2, middle-minSlot/2+1, box.Width()+4, minSlot-2, faded(paperColor, backOpacity))
	text(r, body, x, middle+box.Height()/2, labelSize, inkColor)
}
