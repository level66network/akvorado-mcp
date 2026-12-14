package chart

import "github.com/go-analyze/charts/chartdraw/drawing"

var seriesColors = []drawing.Color{
	rgb(0x4E79A7), rgb(0xF28E2B), rgb(0xE15759), rgb(0x76B7B2), rgb(0x59A14F),
	rgb(0xEDC948), rgb(0xB07AA1), rgb(0xFF9DA7), rgb(0x9C755F), rgb(0x2F4B7C),
	rgb(0xA05195), rgb(0x8CD17D), rgb(0xD37295), rgb(0x499894), rgb(0xD4A6C8),
}

var (
	otherColor = rgb(0xB8BCC4)
	inkColor   = rgb(0x1F2933)
	mutedColor = rgb(0x6B7280)
	barColor   = rgb(0x3A4150)
	paperColor = rgb(0xFFFFFF)
)

func rgb(value uint32) drawing.Color {
	return drawing.Color{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 0xFF}
}

// seriesColor repeats the palette when there are more series than colours.
func seriesColor(i int) drawing.Color { return seriesColors[i%len(seriesColors)] }

func faded(c drawing.Color, alpha uint8) drawing.Color {
	c.A = alpha
	return c
}
