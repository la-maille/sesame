package main

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func adminDo(h http.Handler, method, path, origin string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Host = "sesame.example"
	r.RemoteAddr = "127.0.0.1:40000"
	if method == "POST" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const origin = "https://sesame.example"

// A site whose name is rebound to the admin address is same-origin with it, so the page must not
// answer to that name.
func TestAdminRefusesOtherHosts(t *testing.T) {
	s, _ := newStore(t)
	invite(t, s, "2027-02-09")
	for _, tc := range []struct {
		adminOrigin, host string
		want              int
	}{
		{"https://sesame.lan", "sesame.lan", 200},
		{"https://sesame.lan", "SESAME.lan", 200},
		{"http://localhost:8100", "localhost:8100", 200},
		{"https://sesame.lan", "evil.example", 403},
		{"http://localhost:8100", "evil.example:8100", 403},
		{"http://localhost:8100", "127.0.0.1:8100", 403},
		{"http://localhost:8100", "localhost", 403},
		{"https://sesame.lan", "", 403},
	} {
		c := testConfig()
		c.AdminOrigin = tc.adminOrigin
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = tc.host
		w := httptest.NewRecorder()
		AdminHandler(s, c).ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("origin %s, host %q: %d, want %d", tc.adminOrigin, tc.host, w.Code, tc.want)
		}
		if tc.want == 403 && strings.Contains(w.Body.String(), "Alice") {
			t.Errorf("origin %s, host %q: the page lists invites", tc.adminOrigin, tc.host)
		}
	}
}

func TestAdminList(t *testing.T) {
	s, _ := newStore(t)
	tok, _ := invite(t, s, "2027-02-09")
	s.Open(tok, ip("203.0.113.7"), now.Add(-30*time.Hour)) // closed
	s.Open(tok, ip("203.0.113.8"), now)                    // open
	w := adminDo(AdminHandler(s, testConfig()), "GET", "/", "", nil)
	body := w.Body.String()
	if w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
	checkAdminHeaders(t, w)
	for _, want := range []string{
		`value="2027-02-09T13:00"`, // now + 720h prefilled
		`min="2027-01-10T13:00"`,
		"2027-02-10 00:00", // Alice's expiry
		`name="window" value="24"`,
		">24 hours<", // Alice's window
		`class="ips">1<`,
		"Alice", "active",
		"203.0.113.8", "10 Jan 13:00", "11 Jan 13:00",
		"203.0.113.7", "9 Jan 07:00", "Closed",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

func TestRevokedInviteShowsNoOpenIPs(t *testing.T) {
	s, _ := newStore(t)
	tok, f := invite(t, s, "2027-02-09")
	if _, err := s.Open(tok, ip("203.0.113.8"), now); err != nil {
		t.Fatal(err)
	}
	if err := s.Revoke(f.ID, now); err != nil {
		t.Fatal(err)
	}
	body := adminDo(AdminHandler(s, testConfig()), "GET", "/", "", nil).Body.String()
	for _, want := range []string{"revoked", `class="ips">0<`, "203.0.113.8", "Closed"} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(body, "Open until") || strings.Contains(body, `class="ip-revoke"`) {
		t.Error("revoked invite still shows an open IP")
	}
}

func TestAdminRevokeIP(t *testing.T) {
	s, _ := newStore(t)
	token, f := invite(t, s, "2027-02-09")
	h := AdminHandler(s, testConfig())
	a, b := ip("2001:db8::4"), ip("203.0.113.8")
	if _, err := s.Open(token, a, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(token, b, now); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/friends/%d/ips/%s/revoke", f.ID, a)
	if w := adminDo(h, "GET", path, origin, nil); w.Code == 200 || !s.Allowed(a, now) {
		t.Fatal("GET must not revoke an IP")
	}
	if w := adminDo(h, "POST", path, "https://evil.example", nil); w.Code != 403 || !s.Allowed(a, now) {
		t.Fatal("cross-origin revoke was not refused")
	}
	for _, path := range []string{"/friends/1/ips/bad/revoke", "/friends/1/ips/203.0.113.9/revoke", "/friends/999/ips/203.0.113.8/revoke"} {
		if w := adminDo(h, "POST", path, origin, nil); w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	w := adminDo(h, "POST", path, origin, nil)
	if w.Code != 303 || w.Header().Get("Location") != fmt.Sprintf("/?open=%d#invite-%d", f.ID, f.ID) {
		t.Fatalf("revoke IP: %d %q", w.Code, w.Header().Get("Location"))
	}
	if s.Allowed(a, now) || !s.Allowed(b, now) {
		t.Fatal("expected only the selected IP to close")
	}
	body := adminDo(h, "GET", fmt.Sprintf("/?open=%d", f.ID), "", nil).Body.String()
	if !strings.Contains(body, "<details open>") || strings.Count(body, `class="ip-revoke"`) != 1 || strings.Contains(body, path) {
		t.Error("expected the invite to stay expanded with one IP action")
	}
	if _, err := s.Open(token, a, now.Add(time.Minute)); err != nil {
		t.Fatalf("link cannot reopen the IP: %v", err)
	}
}

var linkRe = regexp.MustCompile(`https://friends\.example/i/[A-Za-z0-9_-]{43}`)

func TestApplyChanges(t *testing.T) {
	s, path := newStore(t)
	token, a := invite(t, s, "2027-02-09")
	_, b := invite(t, s, "2027-02-09")
	_, c := invite(t, s, "2027-02-09")
	address := ip("2001:db8::42")
	if _, err := s.Open(token, address, now); err != nil {
		t.Fatal(err)
	}
	h := AdminHandler(s, testConfig())
	post := func(from string, changes ...string) int {
		return adminDo(h, "POST", "/changes", from, url.Values{"change": changes}).Code
	}
	closeIP := fmt.Sprintf("ip:%d:%s", a.ID, address)
	revoke := fmt.Sprintf("revoke:%d", b.ID)
	remove := fmt.Sprintf("delete:%d", c.ID)
	if code := post("https://evil.example", remove); code != 403 {
		t.Fatalf("cross-origin batch: %d", code)
	}
	if code := post(origin); code != 400 {
		t.Fatalf("empty batch: %d", code)
	}
	for _, invalid := range []string{"delete:bad", "ip:1", "ip:1:bad", "revoke:1:extra", "unknown:1"} {
		if code := post(origin, remove, invalid); code != 400 {
			t.Errorf("%s: %d", invalid, code)
		}
	}
	if code := post(origin, remove, closeIP, revoke, "delete:999"); code != 409 {
		t.Fatalf("stale batch: %d", code)
	}
	if fs := s.Friends(); len(fs) != 3 || fs[1].Status(now) != "active" || !s.Allowed(address, now) {
		t.Fatal("an unsuccessful batch changed access")
	}
	if code := post(origin, remove, closeIP, revoke); code != 200 {
		t.Fatalf("valid batch: %d", code)
	}
	// Verify POST /changes also carries Cache-Control: no-store.
	w := adminDo(h, "POST", "/changes", origin, url.Values{"change": {fmt.Sprintf("edit:%d", a.ID)}, fmt.Sprintf("name:%d", a.ID): {"Alice 2"}})
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("changes headers: %d Cache-Control=%q", w.Code, w.Header().Get("Cache-Control"))
	}
	s, err := OpenStore(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	fs := s.Friends()
	if len(fs) != 2 || fs[0].ID != b.ID || fs[0].Status(now) != "revoked" ||
		fs[1].ID != a.ID || fs[1].Status(now) != "active" || s.Allowed(address, now) {
		t.Fatal("saved state does not match applied changes")
	}
}

func TestEditInvite(t *testing.T) {
	s, path := newStore(t)
	token, original := invite(t, s, "2027-02-09")
	a, b := ip("203.0.113.1"), ip("203.0.113.2")
	if _, err := s.Open(token, a, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(token, b, now); err != nil {
		t.Fatal(err)
	}
	post := func(form url.Values) {
		t.Helper()
		w := adminDo(AdminHandler(s, testConfig()), "POST", "/changes", origin, form)
		if w.Code != 200 {
			t.Fatalf("edit: %d %s", w.Code, w.Body)
		}
	}
	post(url.Values{
		"change": {"edit:1", "ip:1:" + b.String()},
		"name:1": {"  Lou: A & B  "}, "window:1": {"1.5"}, "expires:1": {"2027-01-10T18:00"},
	})
	s, err := OpenStore(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := s.Lookup(token, now)
	if !ok || f.ID != original.ID || f.Name != "Lou: A & B" || f.Window != 90*time.Minute || !f.Expires.Equal(at(18, 0)) {
		t.Fatalf("wrong invite after edit: %+v", f)
	}
	post(url.Values{"change": {"edit:1"}, "expires:1": {"2027-02-01T10:00"}})
	if !s.Allowed(a, at(17, 59)) || s.Allowed(a, at(18, 0)) || s.Allowed(b, now) {
		t.Fatal("extending expiry changed existing IP grants")
	}
	if until, err := s.Open(token, b, now); err != nil || !until.Equal(at(14, 30)) {
		t.Fatalf("next tap: %v, %v", until, err)
	}
}

func TestEditInactiveInvites(t *testing.T) {
	s, _ := newStore(t)
	expired, _, err := s.Invite("Lou", now.Add(-time.Hour), time.Hour, now.Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	revoked, f := invite(t, s, "2027-02-09")
	if err := s.Revoke(f.ID, now); err != nil {
		t.Fatal(err)
	}
	h := AdminHandler(s, testConfig())
	w := adminDo(h, "POST", "/changes", origin, url.Values{"change": {"edit:1"}, "name:1": {"Lou M."}})
	if _, ok := s.Lookup(expired, now); ok || w.Code != 200 || s.Friends()[1].Name != "Lou M." {
		t.Fatal("renaming should leave an expired invite expired")
	}
	w = adminDo(h, "POST", "/changes", origin, url.Values{
		"change": {"edit:1", "edit:2"}, "expires:1": {"2027-02-01T10:00"}, "expires:2": {"2027-02-02T10:00"},
	})
	_, renewed := s.Lookup(expired, now)
	_, active := s.Lookup(revoked, now)
	if w.Code != 200 || !renewed || active {
		t.Fatal("a new expiry should renew only the expired link")
	}
}

func TestInvalidEditCancelsBatch(t *testing.T) {
	s, _ := newStore(t)
	token, _ := invite(t, s, "2027-02-09")
	invite(t, s, "2027-02-09")
	h := AdminHandler(s, testConfig())
	for _, invalid := range []url.Values{
		{}, {"name:2": {" "}}, {"name:2": {strings.Repeat("x", 101)}},
		{"window:2": {"0"}}, {"window:2": {"0.01"}}, {"window:2": {"8785"}}, {"window:2": {"NaN"}},
		{"expires:2": {""}}, {"expires:2": {"2027-01-10T13:00"}}, {"expires:2": {"2027-03-28T02:30"}},
	} {
		invalid["change"] = []string{"edit:1", "edit:2"}
		invalid.Set("name:1", "Bob")
		if w := adminDo(h, "POST", "/changes", origin, invalid); w.Code != 422 {
			t.Errorf("%v: %d", invalid, w.Code)
		}
	}
	w := adminDo(h, "POST", "/changes", origin, url.Values{"change": {"edit:1", "delete:999"}, "name:1": {"Bob"}})
	if f, ok := s.Lookup(token, now); w.Code != 409 || !ok || f.Name != "Alice" {
		t.Fatal("unsuccessful batch changed the invite")
	}
	// Editing a missing invite with invalid/empty fields must report 409, not 422.
	w = adminDo(h, "POST", "/changes", origin, url.Values{"change": {"edit:999"}})
	if w.Code != 409 {
		t.Fatalf("missing invalid edit: got %d, want 409", w.Code)
	}
	// A validation error names the invite and avoids em dashes.
	w = adminDo(h, "POST", "/changes", origin, url.Values{"change": {"edit:1"}, "name:1": {" "}})
	if w.Code != 422 || !strings.Contains(w.Body.String(), "Alice") || strings.Contains(w.Body.String(), "—") {
		t.Fatalf("edit error: %d %q", w.Code, w.Body.String())
	}
}

func checkAdminScripts(t *testing.T, w *httptest.ResponseRecorder, want ...string) {
	t.Helper()
	scripts := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllSubmatch(w.Body.Bytes(), -1)
	if len(scripts) != len(want) {
		t.Fatalf("got %d scripts, want %d", len(scripts), len(want))
	}
	policy := w.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(policy, contentPolicy+"; connect-src 'self'; script-src ") ||
		len(strings.Fields(strings.TrimPrefix(policy, contentPolicy+"; connect-src 'self'; script-src "))) != len(want) {
		t.Fatalf("unexpected admin policy: %s", policy)
	}
	for i, script := range scripts {
		hash := sha256.Sum256(script[1])
		if string(script[1]) != want[i] || !strings.Contains(policy, "'sha256-"+base64.StdEncoding.EncodeToString(hash[:])+"'") {
			t.Errorf("unexpected or unauthorized script %d", i)
		}
	}
}

func TestInviteShowsLinkOnce(t *testing.T) {
	s, _ := newStore(t)
	h := AdminHandler(s, testConfig())
	w := adminDo(h, "POST", "/invite", origin, url.Values{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"24"}})
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	link := linkRe.FindString(w.Body.String())
	if link == "" {
		t.Fatalf("no link in %s", w.Body)
	}
	checkAdminScripts(t, w, copyScript, changesScript)
	if _, ok := s.Lookup(strings.TrimPrefix(link, "https://friends.example/i/"), now); !ok {
		t.Fatal("the link's token doesn't work")
	}
	list := adminDo(h, "GET", "/", "", nil)
	checkAdminScripts(t, list, changesScript)
	if strings.Contains(list.Body.String(), link) {
		t.Fatal("the link is shown again")
	}
	if got, want := s.Friends()[0].Expires, time.Date(2027, 2, 1, 18, 0, 0, 0, time.Local); !got.Equal(want) {
		t.Fatalf("Expires = %v, want %v", got, want)
	}
}

func TestInviteWindow(t *testing.T) {
	s, _ := newStore(t)
	h := AdminHandler(s, testConfig())
	w := adminDo(h, "POST", "/invite", origin, url.Values{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"1.5"}})
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := s.Friends()[0].Window; got != 90*time.Minute {
		t.Fatalf("Window = %v", got)
	}
	if body := adminDo(h, "GET", "/", "", nil).Body.String(); !strings.Contains(body, ">1 hour 30 minutes<") {
		t.Fatalf("list lacks the window: %s", body)
	}
}

func TestRejectedInviteKeepsInput(t *testing.T) {
	s, _ := newStore(t)
	h := AdminHandler(s, testConfig())
	body := adminDo(h, "POST", "/invite", origin, url.Values{"name": {"Bob"}, "expires": {"2027-03-01T09:15"}, "window": {"0"}}).Body.String()
	for _, want := range []string{`value="Bob"`, `value="2027-03-01T09:15"`, `name="window" value="0"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	// An expiry the field can't show is replaced by the default, not left blank.
	body = adminDo(h, "POST", "/invite", origin, url.Values{"name": {"Bob"}, "expires": {"soon"}, "window": {"2"}}).Body.String()
	if !strings.Contains(body, `value="2027-02-09T13:00"`) {
		t.Errorf("default expiry not restored: %s", body)
	}
}

func TestFormMinIsOneMinute(t *testing.T) {
	s, _ := newStore(t)
	body := adminDo(AdminHandler(s, testConfig()), "GET", "/", "", nil).Body.String()
	m := regexp.MustCompile(`name="window"[^>]* min="([^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no min on the window field")
	}
	if d, err := parseHours(m[1]); err != nil || d != time.Minute {
		t.Fatalf("parseHours(min %q) = %v, %v; want 1m", m[1], d, err)
	}
	if _, _, err := s.Invite("Bob", day("2027-02-09"), time.Minute, now); err != nil {
		t.Fatalf("the store refuses the form's min: %v", err)
	}
}

func TestDefaultWindowPrefill(t *testing.T) {
	s, _ := newStore(t)
	c := testConfig()
	c.Window = 30 * time.Minute
	if body := adminDo(AdminHandler(s, c), "GET", "/", "", nil).Body.String(); !strings.Contains(body, `name="window" value="0.5"`) {
		t.Fatalf("%s", body)
	}
}

func TestInviteRejects(t *testing.T) {
	s, _ := newStore(t)
	h := AdminHandler(s, testConfig())
	for _, f := range []url.Values{
		{"name": {""}, "expires": {"2027-02-01T18:00"}, "window": {"24"}},
		{"name": {"Bob"}, "expires": {"2027-01-01T12:00"}},
		{"name": {"Bob"}, "expires": {"2027-01-10T12:59"}}, // now is 13:00
		{"name": {"Bob"}, "expires": {"2027-02-01"}},       // a date alone
		{"name": {"Bob"}, "expires": {"tomorrow"}},
		{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}},
		{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"0"}},
		{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"-1"}},
		{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"0.01"}}, // 36 seconds
		{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"8785"}},
		{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"NaN"}},
		{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"Inf"}},
		{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"1d"}},
	} {
		if w := adminDo(h, "POST", "/invite", origin, f); w.Code != 400 {
			t.Errorf("%v: %d", f, w.Code)
		}
	}
	if len(s.Friends()) != 0 {
		t.Fatal("a rejected invite created a friend")
	}
}

func TestOriginRequired(t *testing.T) {
	s, _ := newStore(t)
	_, f := invite(t, s, "2027-02-09")
	h := AdminHandler(s, testConfig())
	for _, o := range []string{"", "https://evil.example"} {
		for _, path := range []string{"/invite", fmt.Sprintf("/friends/%d/revoke", f.ID), fmt.Sprintf("/friends/%d/delete", f.ID)} {
			w := adminDo(h, "POST", path, o, url.Values{"name": {"Eve"}, "expires": {"2027-02-01T18:00"}, "window": {"24"}})
			if w.Code != 403 {
				t.Errorf("origin %q %s: %d", o, path, w.Code)
			}
		}
	}
	fs := s.Friends()
	if len(fs) != 1 || fs[0].Status(now) != "active" {
		t.Fatalf("state changed: %+v", fs)
	}
}

func TestRevokeDelete(t *testing.T) {
	s, _ := newStore(t)
	_, f := invite(t, s, "2027-02-09")
	h := AdminHandler(s, testConfig())
	w := adminDo(h, "POST", fmt.Sprintf("/friends/%d/revoke", f.ID), origin, nil)
	if w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatalf("revoke: %d %q", w.Code, w.Header().Get("Location"))
	}
	if st := s.Friends()[0].Status(now); st != "revoked" {
		t.Fatalf("status %q", st)
	}
	if w := adminDo(h, "POST", fmt.Sprintf("/friends/%d/delete", f.ID), origin, nil); w.Code != 303 {
		t.Fatalf("delete: %d", w.Code)
	}
	if len(s.Friends()) != 0 {
		t.Fatal("friend still there")
	}
	for _, path := range []string{"/friends/999/revoke", "/friends/999/delete", "/friends/x/delete"} {
		if w := adminDo(h, "POST", path, origin, nil); w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestAdminBodyLimit(t *testing.T) {
	s, _ := newStore(t)
	w := adminDo(AdminHandler(s, testConfig()), "POST", "/invite", origin,
		url.Values{"name": {strings.Repeat("x", 1<<20)}, "expires": {"2027-02-01T18:00"}, "window": {"24"}})
	if w.Code != 413 {
		t.Fatalf("%d", w.Code)
	}
}

// A browser sends "Origin: null" on a form POST from a page with Referrer-Policy no-referrer
// (Fetch standard), which the Origin check refuses: the admin page must use same-origin.
func checkAdminHeaders(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("admin Referrer-Policy = %q, want same-origin", got)
	}
	for _, k := range []string{"Content-Security-Policy", "Cache-Control", "X-Robots-Tag", "X-Content-Type-Options"} {
		if w.Header().Get(k) == "" {
			t.Errorf("admin response lacks %s", k)
		}
	}
}

func TestDuplicateOriginRefused(t *testing.T) {
	s, _ := newStore(t)
	r := httptest.NewRequest("POST", "/invite", strings.NewReader(url.Values{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"24"}}.Encode()))
	r.Host = "sesame.example"
	r.RemoteAddr = "127.0.0.1:40000"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Add("Origin", origin)
	r.Header.Add("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	AdminHandler(s, testConfig()).ServeHTTP(w, r)
	if w.Code != 403 || len(s.Friends()) != 0 {
		t.Fatalf("%d, %d friends", w.Code, len(s.Friends()))
	}
}

func TestOriginNullRefused(t *testing.T) {
	s, _ := newStore(t)
	w := adminDo(AdminHandler(s, testConfig()), "POST", "/invite", "null", url.Values{"name": {"Bob"}, "expires": {"2027-02-01T18:00"}, "window": {"24"}})
	if w.Code != 403 || len(s.Friends()) != 0 {
		t.Fatalf("%d, %d friends", w.Code, len(s.Friends()))
	}
}
