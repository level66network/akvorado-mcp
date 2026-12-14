package chart

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/go-analyze/charts"
	"github.com/go-analyze/charts/chartdraw"
)

func sankey(flows ...Flow) SankeySpec {
	return SankeySpec{Title: "Paths", Columns: []string{"SrcAS", "DstAS"}, Flows: flows,
		Format: func(float64) string { return "1 Gbit/s" }}
}

func flow(value int64, path ...string) Flow { return Flow{Path: path, Value: value} }

func otherFlow(value int64) Flow {
	return Flow{Path: []string{"Other", "Other"}, Value: value, Other: true}
}

func layout(t *testing.T, spec SankeySpec) sankeyLayout {
	t.Helper()
	l, err := layoutSankey(spec)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func column(l sankeyLayout, i int) []sankeyBar {
	out := []sankeyBar{}
	for _, b := range l.bars {
		if b.column == i {
			out = append(out, b)
		}
	}
	slices.SortFunc(out, func(a, b sankeyBar) int { return a.y - b.y })
	return out
}

func TestSankeyOrdersBarsWithOtherLast(t *testing.T) {
	bars := column(layout(t, sankey(flow(100, "a", "x"), flow(300, "b", "x"), otherFlow(900))), 0)
	names := []string{}
	for _, b := range bars {
		names = append(names, b.name)
	}
	if !slices.Equal(names, []string{"b", "a", "Other"}) {
		t.Fatalf("order = %v", names)
	}
	if diff := bars[0].height - 3*bars[1].height; diff < -2 || diff > 2 {
		t.Errorf("heights = %d, %d", bars[0].height, bars[1].height)
	}
}

func TestSankeyKeepsLabelsApart(t *testing.T) {
	flows := []Flow{flow(1_000_000, "big", "x")}
	for i := range 24 {
		flows = append(flows, flow(1, "small"+strings.Repeat("l", i), "x"))
	}
	l := layout(t, sankey(flows...))
	for i := range 2 {
		bars := column(l, i)
		for j, b := range bars {
			if b.height < 1 || b.y < 0 || b.y+b.height > l.height {
				t.Errorf("bar %+v outside the image of height %d", b, l.height)
			}
			if j > 0 && (2*b.y+b.height)-(2*bars[j-1].y+bars[j-1].height) < 32 {
				t.Errorf("centres too close: %+v and %+v", bars[j-1], b)
			}
		}
	}
}

func TestSankeyKeepsColumnsApart(t *testing.T) {
	bars := layout(t, sankey(flow(5, "AS64500", "AS64500"))).bars
	if len(bars) != 2 || bars[0].column == bars[1].column {
		t.Errorf("bars = %+v", bars)
	}
}

func TestSankeyLabelsEmptyValues(t *testing.T) {
	l := layout(t, sankey(flow(5, "", "edge1")))
	if got := column(l, 0)[0].name; got != "(empty)" {
		t.Errorf("name = %q", got)
	}
}

func TestSankeyDrawsOtherAlone(t *testing.T) {
	spec := sankey(otherFlow(5))
	if l := layout(t, spec); len(l.bands) != 1 || l.bands[0].colour != -1 {
		t.Errorf("bands = %+v", l.bands)
	}
	if _, err := RenderSankey(spec); err != nil {
		t.Error(err)
	}
}

func TestSankeyRejects(t *testing.T) {
	oneColumn := sankey(flow(5, "a"))
	oneColumn.Columns = []string{"SrcAS"}
	for name, spec := range map[string]SankeySpec{
		"one column": oneColumn,
		"short path": sankey(flow(5, "a")),
		"no flows":   sankey(),
		"only zeros": sankey(flow(0, "a", "b")),
	} {
		if _, err := RenderSankey(spec); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func has(img image.Image, want color.RGBA) bool {
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if color.RGBAModel.Convert(img.At(x, y)) == want {
				return true
			}
		}
	}
	return false
}

func TestRenderSankey(t *testing.T) {
	spec := sankey(flow(500, "a", "b", "c"), flow(200, "d", "b", "e"))
	spec.Columns = []string{"SrcAS", "ExporterName", "DstAS"}
	want := layout(t, spec)
	data, err := RenderSankey(spec)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size.X != want.width || size.Y != want.height {
		t.Errorf("size = %v, want %d x %d", size, want.width, want.height)
	}
	for name, c := range map[string]color.RGBA{
		"first series": {0x4E, 0x79, 0xA7, 0xFF},
		"later bars":   {0x3A, 0x41, 0x50, 0xFF},
	} {
		if !has(img, c) {
			t.Errorf("colour of %s not used", name)
		}
	}
}

func TestSankeyLeavesRoomForLabels(t *testing.T) {
	for _, columns := range []int{2, 6, 12} {
		path := make([]string, columns)
		spec := sankey(flow(5, path...))
		spec.Columns = make([]string, columns)
		l := layout(t, spec)
		for i := range columns {
			end := l.width
			if i < columns-1 {
				end = column(l, i+1)[0].x
			}
			if room := end - column(l, i)[0].x - barWidth; room < labelRoom {
				t.Errorf("%d columns: %d pixels right of column %d", columns, room, i)
			}
		}
	}
}

func TestSankeyFitsWideLabels(t *testing.T) {
	r := chartdraw.PNG(10, 10)
	r.SetFont(charts.GetDefaultFont())
	got := fitLabel(r, strings.Repeat("W", 60), "999 Gbit/s")
	if width := r.MeasureText(got).Width(); width > labelRoom-2*labelSpace {
		t.Errorf("%q is %d pixels wide", got, width)
	}
	if !strings.HasSuffix(got, "  999 Gbit/s") {
		t.Errorf("rate lost: %q", got)
	}
}

// Interface descriptions often differ only at their end.
func TestSankeyTellsSimilarNamesApart(t *testing.T) {
	r := chartdraw.PNG(10, 10)
	r.SetFont(charts.GetDefaultFont())
	first := fitLabel(r, "Transit: Example Carrier Frankfurt port 1", "999 Gbit/s")
	second := fitLabel(r, "Transit: Example Carrier Frankfurt port 2", "999 Gbit/s")
	if first == second {
		t.Errorf("both labelled %q", first)
	}
}

func TestSankeyWritesEachHeadingOnce(t *testing.T) {
	heading := func(flows ...Flow) []color.Color {
		data, err := RenderSankey(sankey(flows...))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		out := []color.Color{}
		for y := titleLine + 8; y < headerSize-8; y++ {
			for x := range img.Bounds().Dx() {
				out = append(out, img.At(x, y))
			}
		}
		return out
	}
	one := heading(flow(5, "a", "b"))
	many := heading(flow(5, "a", "b"), flow(5, "c", "d"), flow(5, "e", "f"))
	if !slices.Equal(one, many) {
		t.Error("headings change with the number of bars")
	}
}
