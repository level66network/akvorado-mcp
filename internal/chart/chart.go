// Package chart draws traffic graphs as PNG images.
package chart

import (
	"errors"
	"fmt"
	"time"

	"github.com/go-analyze/charts"
)

const (
	width       = 1200
	height      = 600
	padding     = 16
	timeLabels  = 8
	strokeWidth = 2
	fillOpacity = 200
	// maxName keeps long AS and interface names from crowding the legend.
	maxName = 40
)

// Series is one line or layer of a chart.
type Series struct {
	Name   string
	Values []int64
}

// Spec describes a chart over time. Every series has one value per time.
type Spec struct {
	Title  string
	Times  []time.Time
	Series []Series
	// Stacked layers the series on top of each other.
	Stacked bool
	// Format labels the value axis.
	Format func(float64) string
}

// Render draws the chart as a PNG image.
func Render(spec Spec) ([]byte, error) {
	if len(spec.Series) == 0 || len(spec.Times) == 0 {
		return nil, errors.New("nothing to draw")
	}
	values := make([][]float64, len(spec.Series))
	names := make([]string, len(spec.Series))
	for i, series := range spec.Series {
		if len(series.Values) != len(spec.Times) {
			return nil, fmt.Errorf("series %q has %d values for %d times", series.Name, len(series.Values), len(spec.Times))
		}
		names[i] = shorten(series.Name)
		values[i] = make([]float64, len(series.Values))
		for j, value := range series.Values {
			values[i][j] = float64(value)
		}
	}
	painter := charts.NewPainter(charts.PainterOptions{Width: width, Height: height})
	if err := painter.LineChart(options(spec, values, names)); err != nil {
		return nil, fmt.Errorf("drawing chart: %w", err)
	}
	return painter.Bytes()
}

func options(spec Spec, values [][]float64, names []string) charts.LineChartOption {
	return charts.LineChartOption{
		Theme:      charts.GetTheme(charts.ThemeLight),
		Padding:    charts.NewBoxEqual(padding),
		SeriesList: charts.NewSeriesListLine(values),
		Title:      charts.TitleOption{Text: spec.Title},
		// The legend goes under the title, where it can wrap.
		Legend: charts.LegendOption{SeriesNames: names, Offset: charts.OffsetStr{Top: "32"}},
		XAxis:  charts.XAxisOption{Labels: timeAxis(spec.Times), LabelCount: timeLabels},
		YAxis: []charts.YAxisOption{{
			Min: charts.Ptr(0.0), ValueFormatter: spec.Format,
		}},
		StackSeries:     charts.Ptr(spec.Stacked),
		FillOpacity:     fillOpacity,
		LineStrokeWidth: strokeWidth,
		Symbol:          charts.Symbol{Shape: charts.SymbolNone},
	}
}

// timeAxis shows the date only when the range spans more than a day.
func timeAxis(times []time.Time) []string {
	layout := "15:04"
	if times[len(times)-1].Sub(times[0]) > 24*time.Hour {
		layout = "01-02 15:04"
	}
	labels := make([]string, len(times))
	for i, t := range times {
		labels[i] = t.UTC().Format(layout)
	}
	return labels
}

func shorten(name string) string { return shortenTo(name, maxName) }

func shortenTo(name string, limit int) string {
	runes := []rune(name)
	if len(runes) <= limit {
		return name
	}
	return string(runes[:limit-1]) + "…"
}
