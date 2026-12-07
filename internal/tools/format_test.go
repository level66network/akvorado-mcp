package tools

import "testing"

func TestReadable(t *testing.T) {
	cases := []struct {
		value int64
		units string
		want  string
	}{
		{0, "l3bps", "0 bit/s"},
		{999, "l3bps", "999 bit/s"},
		{1000, "l3bps", "1.00 kbit/s"},
		{1_293_112_732, "l3bps", "1.29 Gbit/s"},
		{25_480_000, "l2bps", "25.5 Mbit/s"},
		{412_000_000_000, "l2bps", "412 Gbit/s"},
		{999_999, "l3bps", "1.00 Mbit/s"},
		{3_200_000_000_000_000, "l3bps", "3200 Tbit/s"},
		{-2_500_000, "l3bps", "-2.50 Mbit/s"},
		{35_345, "pps", "35.3 kpkt/s"},
		{12, "fps", "12 flows/s"},
		{42, "inl2%", "42%"},
		{7, "outl2%", "7%"},
	}
	for _, tc := range cases {
		if got := readable(tc.value, tc.units); got != tc.want {
			t.Errorf("readable(%d, %s) = %q, want %q", tc.value, tc.units, got, tc.want)
		}
	}
}
