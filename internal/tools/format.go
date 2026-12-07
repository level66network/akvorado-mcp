package tools

import (
	"fmt"
	"math"
)

const (
	step = 1000
	// Values from here on round up to the next prefix with three digits.
	promoteAt = 999.5
)

var prefixes = []string{"", "k", "M", "G", "T"}

// readable renders a rate for humans, like "1.29 Gbit/s".
func readable(value int64, units string) string {
	suffix := "bit/s"
	switch units {
	case "pps":
		suffix = "pkt/s"
	case "fps":
		suffix = "flows/s"
	case "inl2%", "outl2%":
		return fmt.Sprintf("%d%%", value)
	}
	scaled, prefix := math.Abs(float64(value)), 0
	for scaled >= promoteAt && prefix < len(prefixes)-1 {
		scaled /= step
		prefix++
	}
	if value < 0 {
		scaled = -scaled
	}
	return fmt.Sprintf("%.*f %s%s", decimals(scaled, prefix), scaled, prefixes[prefix], suffix)
}

// decimals keeps three significant digits for scaled values.
func decimals(scaled float64, prefix int) int {
	switch magnitude := math.Abs(scaled); {
	case prefix == 0 || magnitude >= 99.95:
		return 0
	case magnitude >= 9.995:
		return 1
	default:
		return 2
	}
}

// signed renders a change, with a plus sign for an increase.
func signed(value int64, units string) string {
	if value > 0 {
		return "+" + readable(value, units)
	}
	return readable(value, units)
}
