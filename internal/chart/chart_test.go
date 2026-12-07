package chart_test

import (
	"bytes"
	"image/png"
	"testing"
	"time"

	"github.com/level66network/akvorado-mcp/internal/chart"
)

func spec(stacked bool, series ...chart.Series) chart.Spec {
	start := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	s := chart.Spec{Title: "Traffic", Stacked: stacked, Series: series,
		Format: func(float64) string { return "1 Gbit/s" }}
	for i := range 24 {
		s.Times = append(s.Times, start.Add(time.Duration(i)*time.Hour))
	}
	return s
}

func ramp(name string, factor int64) chart.Series {
	values := make([]int64, 24)
	for i := range values {
		values[i] = int64(i) * factor
	}
	return chart.Series{Name: name, Values: values}
}

func TestRender(t *testing.T) {
	for _, stacked := range []bool{false, true} {
		data, err := chart.Render(spec(stacked, ramp("AS64500: Example", 1000), ramp("Other", 500)))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if size := img.Bounds().Size(); size.X != 1200 || size.Y != 600 {
			t.Errorf("size = %v", size)
		}
	}
}

func TestRenderRejects(t *testing.T) {
	short := chart.Series{Name: "short", Values: []int64{1}}
	for name, s := range map[string]chart.Spec{
		"no series": spec(false),
		"no times":  {Series: []chart.Series{short}},
		"mismatch":  spec(false, short),
	} {
		if _, err := chart.Render(s); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
