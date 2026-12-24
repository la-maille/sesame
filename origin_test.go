package main

import "testing"

func TestParseOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://sesame.lan":      "https://sesame.lan",
		"https://sesame.lan/":     "https://sesame.lan",
		"https://sesame.lan:443":  "https://sesame.lan",
		"http://sesame.lan:80":    "http://sesame.lan",
		"http://[::1]:80":         "http://[::1]",
		"http://127.0.0.1:8100":   "http://127.0.0.1:8100",
		"HTTPS://Sesame.LAN":      "https://sesame.lan",
		"HTTPS://Sesame.LAN:443/": "https://sesame.lan",
	} {
		got, err := ParseOrigin(in)
		if err != nil || got != want {
			t.Errorf("ParseOrigin(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "sesame.lan", "https://sesame.lan/admin", "ftp://sesame.lan", "https://", "https://sesame.lan?x=1", "https://sesame.lan?", "https://sesame.lan#", "https://u@sesame.lan"} {
		if got, err := ParseOrigin(in); err == nil {
			t.Errorf("ParseOrigin(%q) = %q, want an error", in, got)
		}
	}
}
