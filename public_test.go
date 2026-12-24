package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testConfig() Config {
	return Config{
		PublicURL:     "https://friends.example",
		AdminOrigin:   "https://sesame.example",
		IPHeader:      "X-Forwarded-For",
		Window:        24 * time.Hour,
		DefaultExpiry: 720 * time.Hour,
		Now:           func() time.Time { return now },
	}
}

type pub struct {
	t     *testing.T
	s     *Store
	h     http.Handler
	token string
}

func newPub(t *testing.T, c Config) *pub {
	s, _ := newStore(t)
	tok, _ := invite(t, s, "2027-02-09")
	return &pub{t: t, s: s, h: PublicHandler(s, c), token: tok}
}

func do(h http.Handler, method, path, xff, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:40000"
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	if method == "POST" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func checkHeaders(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	want := map[string]string{
		"Content-Security-Policy": "default-src 'none'; img-src data:; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'",
		"Referrer-Policy":         "no-referrer",
		"Cache-Control":           "no-store",
		"X-Robots-Tag":            "noindex",
		"X-Content-Type-Options":  "nosniff",
	}
	for k, v := range want {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestGetChangesNothing(t *testing.T) {
	p := newPub(t, testConfig())
	w := do(p.h, "GET", "/i/"+p.token, "203.0.113.7", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Alice") || !strings.Contains(w.Body.String(), "access for <strong>24 hours</strong>") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	checkHeaders(t, w)
	if p.s.Allowed(ip("203.0.113.7"), now) {
		t.Fatal("a GET opened the IP")
	}
}

func TestTapOpens(t *testing.T) {
	p := newPub(t, testConfig())
	w := do(p.h, "POST", "/i/"+p.token, "203.0.113.7", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "203.0.113.7") || !strings.Contains(w.Body.String(), "has access until") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	checkHeaders(t, w)
	if !p.s.Allowed(ip("203.0.113.7"), now) {
		t.Fatal("the tap didn't open the IP")
	}
}

func TestGetShowsOpenWindow(t *testing.T) {
	p := newPub(t, testConfig())
	do(p.h, "POST", "/i/"+p.token, "203.0.113.7", "")
	w := do(p.h, "GET", "/i/"+p.token, "203.0.113.7", "")
	if !strings.Contains(w.Body.String(), "This connection has access until") {
		t.Fatalf("%s", w.Body)
	}
}

func TestRenewPageShowsWindow(t *testing.T) {
	p := newPub(t, testConfig())
	do(p.h, "POST", "/i/"+p.token, "203.0.113.7", "")
	w := do(p.h, "GET", "/i/"+p.token, "203.0.113.7", "")
	if !strings.Contains(w.Body.String(), "Renew access for <strong>24 hours</strong>.") {
		t.Fatalf("%s", w.Body)
	}
}

func TestUnknownTokenEmpty404(t *testing.T) {
	p := newPub(t, testConfig())
	for _, c := range []struct{ method, path string }{
		{"GET", "/i/nope"}, {"POST", "/i/nope"}, {"GET", "/"}, {"GET", "/i/"},
	} {
		w := do(p.h, c.method, c.path, "203.0.113.7", "")
		if w.Code != 404 || w.Body.Len() != 0 {
			t.Errorf("%s %s: %d %q", c.method, c.path, w.Code, w.Body)
		}
		checkHeaders(t, w)
	}
}

func TestLocalAddressRefused(t *testing.T) {
	p := newPub(t, testConfig())
	w := do(p.h, "POST", "/i/"+p.token, "192.168.1.5", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "local network") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if p.s.Allowed(ip("192.168.1.5"), now) {
		t.Fatal("a local address was opened")
	}
	c := testConfig()
	c.AllowPrivate = true
	p2 := newPub(t, c)
	do(p2.h, "POST", "/i/"+p2.token, "192.168.1.5", "")
	if !p2.s.Allowed(ip("192.168.1.5"), now) {
		t.Fatal("AllowPrivate didn't open a local address")
	}
}

func TestBadHeader(t *testing.T) {
	p := newPub(t, testConfig())
	w := do(p.h, "POST", "/i/"+p.token, "1.2.3.4, 5.6.7.8", "")
	if w.Code != 400 {
		t.Fatalf("%d", w.Code)
	}
	if p.s.Allowed(ip("1.2.3.4"), now) || p.s.Allowed(ip("5.6.7.8"), now) {
		t.Fatal("a bad header opened an IP")
	}
}

func TestCheck(t *testing.T) {
	p := newPub(t, testConfig())
	do(p.h, "POST", "/i/"+p.token, "203.0.113.7", "")
	w := do(p.h, "GET", "/check", "203.0.113.7", "")
	if w.Code != 200 || w.Body.Len() != 0 {
		t.Fatalf("open IP: %d %q", w.Code, w.Body)
	}
	checkHeaders(t, w)
	for _, xff := range []string{"203.0.113.8", "203.0.113.7, 1.1.1.1", ""} {
		w := do(p.h, "GET", "/check", xff, "")
		if w.Code != 404 || w.Body.Len() != 0 {
			t.Errorf("xff %q: %d %q", xff, w.Code, w.Body)
		}
	}
}

func TestNameEscaped(t *testing.T) {
	s, _ := newStore(t)
	tok, _, err := s.Invite("<script>", day("2027-02-09"), 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	w := do(PublicHandler(s, testConfig()), "GET", "/i/"+tok, "203.0.113.7", "")
	if strings.Contains(w.Body.String(), "<script>") || !strings.Contains(w.Body.String(), "&lt;script&gt;") {
		t.Fatalf("%s", w.Body)
	}
}

func TestPublicBodyLimit(t *testing.T) {
	p := newPub(t, testConfig())
	w := do(p.h, "POST", "/i/"+p.token, "203.0.113.7", "a="+strings.Repeat("x", 1<<20))
	if w.Code != 413 {
		t.Fatalf("%d", w.Code)
	}
	if p.s.Allowed(ip("203.0.113.7"), now) {
		t.Fatal("an oversized POST opened the IP")
	}
}

func TestFriendPageShowsOwnWindow(t *testing.T) {
	s, _ := newStore(t)
	tok, _, err := s.Invite("Alice", day("2027-02-09"), 2*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	h := PublicHandler(s, testConfig())
	if w := do(h, "GET", "/i/"+tok, "203.0.113.7", ""); !strings.Contains(w.Body.String(), "access for <strong>2 hours</strong>") {
		t.Fatalf("%s", w.Body)
	}
	w := do(h, "POST", "/i/"+tok, "203.0.113.7", "")
	if !strings.Contains(w.Body.String(), when(now.Add(2*time.Hour))) {
		t.Fatalf("%s", w.Body)
	}
}

func TestFriendPageTapCappedByExpiry(t *testing.T) {
	s, _ := newStore(t)
	end := now.Add(30 * time.Minute)
	tok, _, err := s.Invite("Alice", end, 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	w := do(PublicHandler(s, testConfig()), "POST", "/i/"+tok, "203.0.113.7", "")
	if body := w.Body.String(); !strings.Contains(body, when(end)) || strings.Contains(body, when(now.Add(24*time.Hour))) {
		t.Fatalf("%s", body)
	}
}

func TestSpan(t *testing.T) {
	for d, want := range map[time.Duration]string{
		time.Hour:                    "1 hour",
		24 * time.Hour:               "24 hours",
		48 * time.Hour:               "2 days",
		25 * time.Hour:               "25 hours",
		time.Minute:                  "1 minute",
		45 * time.Minute:             "45 minutes",
		90 * time.Minute:             "1 hour 30 minutes",
		2*time.Hour + time.Minute:    "2 hours 1 minute",
		90*time.Minute + time.Second: "1h30m1s",
	} {
		if got := span(d); got != want {
			t.Errorf("span(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestCheckDenyStatus(t *testing.T) {
	c := testConfig()
	c.DenyStatus = 403
	p := newPub(t, c)
	if w := do(p.h, "GET", "/check", "203.0.113.7", ""); w.Code != 403 || w.Body.Len() != 0 {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
}
