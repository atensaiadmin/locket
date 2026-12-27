package main

import "testing"

func TestSemverCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.5.4", "v0.5.4", 0},
		{"0.5.4", "v0.5.4", 0},
		{"v0.5.0", "v0.4.9", 1},
		{"v0.4.10", "v0.4.9", 1}, // numeric, not string, comparison
		{"v0.5.0", "v0.10.0", -1},
		{"dev", "v0.5.4", -1}, // unparseable never counts as newer
		{"", "v0.5.4", -1},
	}
	for _, c := range cases {
		if got := semverCompare(c.a, c.b); got != c.want {
			t.Errorf("semverCompare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
