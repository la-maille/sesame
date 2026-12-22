package main

import "testing"

func TestParseOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://sesame.lan":    "https://sesame.lan",
		"https://sesame.lan/":   "https://sesame.lan",
		"http://127.0.0.1:8100": "http://127.0.0.1:8100",
		"HTTPS://Sesame.LAN":    "https://sesame.lan",
	} {
		got, err := ParseOrigin(in)
		if err != nil || got != want {
			t.Errorf("ParseOrigin(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "sesame.lan", "https://sesame.lan/admin", "ftp://sesame.lan", "https://", "https://sesame.lan?x=1", "https://u@sesame.lan"} {
		if got, err := ParseOrigin(in); err == nil {
			t.Errorf("ParseOrigin(%q) = %q, want an error", in, got)
		}
	}
}
