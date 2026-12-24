package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestParseTrusted(t *testing.T) {
	p, err := ParseTrusted("127.0.0.1,::1")
	if err != nil || len(p) != 2 {
		t.Fatalf("ParseTrusted = %v, %v", p, err)
	}
	if _, err := ParseTrusted("10.0.0.0/8"); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseTrusted("nope"); err == nil {
		t.Fatal("accepted nope")
	}
	if _, err := ParseTrusted("fe80::1%eth0"); err == nil {
		t.Fatal("accepted zoned IPv6 address")
	}
	mapped, err := ParseTrusted("::ffff:10.0.0.0/104")
	if err != nil || len(mapped) != 1 || !mapped[0].Contains(netip.MustParseAddr("10.0.0.7")) {
		t.Fatalf("mapped CIDR = %v, %v; want prefix matching 10.0.0.7", mapped, err)
	}
	hMapped := RequireTrustedPeer(mapped, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	r := httptest.NewRequest("GET", "/check", nil)
	r.RemoteAddr = "[::ffff:10.0.0.7]:5000"
	w := httptest.NewRecorder()
	hMapped.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("mapped peer got %d, want 200", w.Code)
	}
}

func TestRequireTrustedPeer(t *testing.T) {
	trusted, _ := ParseTrusted("127.0.0.1,::1")
	h := RequireTrustedPeer(trusted, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for addr, want := range map[string]int{
		"127.0.0.1:5000":   200,
		"203.0.113.9:5000": 403,
		"[::1]:5000":       200,
	} {
		r := httptest.NewRequest("GET", "/check", nil)
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d, want %d", addr, w.Code, want)
		}
		if want == 403 && w.Body.Len() != 0 {
			t.Errorf("%s: non-empty 403 body", addr)
		}
	}
}

func TestHeaderIP(t *testing.T) {
	one := func(v string) http.Header { h := http.Header{}; h.Set("X-Forwarded-For", v); return h }
	if a, ok := HeaderIP(one("203.0.113.7"), "X-Forwarded-For"); !ok || a != netip.MustParseAddr("203.0.113.7") {
		t.Fatalf("plain: %v %v", a, ok)
	}
	if a, ok := HeaderIP(one("::ffff:203.0.113.7"), "X-Forwarded-For"); !ok || a != netip.MustParseAddr("203.0.113.7") {
		t.Fatalf("mapped: %v %v", a, ok)
	}
	for _, v := range []string{"1.2.3.4, 5.6.7.8", "1.2.3.4:80", "", "junk"} {
		if _, ok := HeaderIP(one(v), "X-Forwarded-For"); ok {
			t.Errorf("accepted %q", v)
		}
	}
	two := http.Header{}
	two.Add("X-Forwarded-For", "1.2.3.4")
	two.Add("X-Forwarded-For", "5.6.7.8")
	if _, ok := HeaderIP(two, "X-Forwarded-For"); ok {
		t.Error("accepted two header lines")
	}
	if _, ok := HeaderIP(http.Header{}, "X-Forwarded-For"); ok {
		t.Error("accepted a missing header")
	}
}

func TestIsLocal(t *testing.T) {
	for _, a := range []string{"192.168.1.5", "10.0.0.2", "100.64.1.1", "127.0.0.1", "fe80::1", "fd00::1", "0.0.0.0", "224.0.0.1", "ff02::1"} {
		if !IsLocal(netip.MustParseAddr(a)) {
			t.Errorf("%s not local", a)
		}
	}
	for _, a := range []string{"203.0.113.7", "2001:db8::1"} {
		if IsLocal(netip.MustParseAddr(a)) {
			t.Errorf("%s local", a)
		}
	}
}
