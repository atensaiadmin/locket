package main

import "testing"

func TestNormalizePBVersion(t *testing.T) {
	cases := map[string]string{
		"pocketbase version 0.39.10\n": "0.39.10",
		"0.22.0\n":                     "0.22.0",
		"v0.40.6":                      "0.40.6",
		"":                             "",
		"   \n":                        "",
	}
	for in, want := range cases {
		if got := normalizePBVersion(in); got != want {
			t.Errorf("normalizePBVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
