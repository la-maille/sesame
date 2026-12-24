package main

import (
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	_ "time/tzdata" // the Nix build sandbox has no zoneinfo
)

func TestMain(m *testing.M) {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		panic(err)
	}
	time.Local = loc
	os.Exit(m.Run())
}

var now = time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC).In(time.Local)

func at(h, m int) time.Time { return time.Date(2027, 1, 10, h, m, 0, 0, time.Local) }

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := OpenStore(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	return s, path
}

// day is the local midnight that ends date (2006-01-02).
func day(date string) time.Time {
	d, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil {
		panic(err)
	}
	return d.AddDate(0, 0, 1)
}

// invite adds Alice with access through date.
func invite(t *testing.T, s *Store, date string) (string, Friend) {
	t.Helper()
	tok, f, err := s.Invite("Alice", day(date), 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	return tok, f
}

func ip(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestParseExpiry(t *testing.T) {
	for v, want := range map[string]string{
		"2027-02-09T18:30": "2027-02-09T18:30:00+01:00",
		"2027-07-01T09:00": "2027-07-01T09:00:00+02:00",
	} {
		got, err := ParseExpiry(v)
		w, _ := time.Parse(time.RFC3339, want)
		if err != nil || !got.Equal(w) {
			t.Errorf("ParseExpiry(%q) = %v, %v; want %v", v, got, err, w)
		}
	}
	// When the clocks go back, 02:30 happens twice: either is fine (Go doesn't say which).
	if got, err := ParseExpiry("2027-10-31T02:30"); err != nil || got.Format(ExpiryLayout) != "2027-10-31T02:30" {
		t.Errorf("ParseExpiry(2027-10-31T02:30) = %v, %v", got, err)
	}
	for _, v := range []string{"", "2027-02-09", "tomorrow", "2027-02-30T10:00", "2027-02-09T25:00", "2027-02-09 18:30", "2027-02-09T18:30:15", "2027-03-28T02:30"} {
		if _, err := ParseExpiry(v); err == nil {
			t.Errorf("ParseExpiry(%q) accepted", v)
		}
	}
}

func TestExpiryAtATime(t *testing.T) {
	s, _ := newStore(t)
	end := at(15, 30)
	tok, f, err := s.Invite("Alice", end, 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Expires.Equal(end) {
		t.Fatalf("Expires = %v", f.Expires)
	}
	until, err := s.Open(tok, ip("203.0.113.7"), now)
	if err != nil || !until.Equal(end) {
		t.Fatalf("Open = %v, %v; want %v", until, err, end)
	}
	if !s.Allowed(ip("203.0.113.7"), end.Add(-time.Second)) {
		t.Fatal("not allowed just before the expiry")
	}
	if s.Allowed(ip("203.0.113.7"), end) {
		t.Fatal("allowed at the expiry")
	}
	if st := s.Friends()[0].Status(end); st != "expired" {
		t.Fatalf("Status = %q", st)
	}
}

func TestInviteAndLookup(t *testing.T) {
	s, path := newStore(t)
	tok, f := invite(t, s, "2027-02-09")
	if len(tok) != 43 {
		t.Fatalf("token length %d, want 43", len(tok))
	}
	got, ok := s.Lookup(tok, now)
	if !ok || got.ID != f.ID || got.Name != "Alice" {
		t.Fatalf("Lookup = %+v, %v", got, ok)
	}
	if _, ok := s.Lookup("x", now); ok {
		t.Fatal("Lookup found an unknown token")
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), tok) {
		t.Fatal("state file contains the token")
	}
}

func TestInviteRejectsBadInput(t *testing.T) {
	s, _ := newStore(t)
	for _, c := range []struct {
		name    string
		expires time.Time
		window  time.Duration
	}{
		{"  ", day("2027-02-09"), time.Hour},
		{strings.Repeat("a", 101), day("2027-02-09"), time.Hour},
		{"Bob", day("2027-01-09"), time.Hour},
		{"Bob", now, time.Hour},
		{"Bob", time.Time{}, time.Hour},
		{"Bob", day("2027-02-09"), 0},
		{"Bob", day("2027-02-09"), -time.Hour},
		{"Bob", day("2027-02-09"), 59 * time.Second},
		{"Bob", day("2027-02-09"), MaxWindow + time.Second},
	} {
		if _, _, err := s.Invite(c.name, c.expires, c.window, now); err == nil {
			t.Errorf("Invite(%q, %v, %v) accepted", c.name, c.expires, c.window)
		}
	}
	if len(s.Friends()) != 0 {
		t.Fatal("a rejected invite created a friend")
	}
}

func TestOpenWindow(t *testing.T) {
	s, _ := newStore(t)
	tok, _ := invite(t, s, "2027-02-09")
	until, err := s.Open(tok, ip("203.0.113.7"), now)
	if err != nil {
		t.Fatal(err)
	}
	if !until.Equal(now.Add(24 * time.Hour)) {
		t.Fatalf("until = %v", until)
	}
	if !s.Allowed(ip("203.0.113.7"), now.Add(23*time.Hour+59*time.Minute)) {
		t.Fatal("not allowed inside the window")
	}
	if s.Allowed(ip("203.0.113.7"), now.Add(24*time.Hour)) {
		t.Fatal("allowed at the window's end")
	}
	if s.Allowed(ip("203.0.113.8"), now) {
		t.Fatal("another IP allowed")
	}
}

func TestOpenCappedByExpiry(t *testing.T) {
	s, _ := newStore(t)
	tok, _ := invite(t, s, "2027-01-10")
	until, err := s.Open(tok, ip("203.0.113.7"), at(20, 0))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := time.Parse(time.RFC3339, "2027-01-11T00:00:00+01:00")
	if !until.Equal(want) {
		t.Fatalf("until = %v, want %v", until, want)
	}
}

func TestOwnWindow(t *testing.T) {
	s, _ := newStore(t)
	tok, f, err := s.Invite("Alice", day("2027-02-09"), 90*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if f.Window != 90*time.Minute {
		t.Fatalf("Window = %v", f.Window)
	}
	until, err := s.Open(tok, ip("203.0.113.7"), now)
	if err != nil || !until.Equal(now.Add(90*time.Minute)) {
		t.Fatalf("Open = %v, %v", until, err)
	}
	if s.Allowed(ip("203.0.113.7"), until) {
		t.Fatal("allowed at the window's end")
	}
}

func TestReopenRestarts(t *testing.T) {
	s, _ := newStore(t)
	tok, _ := invite(t, s, "2027-02-09")
	s.Open(tok, ip("203.0.113.7"), now)
	until, _ := s.Open(tok, ip("203.0.113.7"), now.Add(10*time.Hour))
	if !until.Equal(now.Add(34 * time.Hour)) {
		t.Fatalf("until = %v", until)
	}
	if n := len(s.Friends()[0].IPs); n != 1 {
		t.Fatalf("%d IP entries, want 1", n)
	}
}

func TestMaxThreeIPs(t *testing.T) {
	s, _ := newStore(t)
	tok, _ := invite(t, s, "2027-02-09")
	ips := []string{"203.0.113.1", "203.0.113.2", "203.0.113.3", "203.0.113.4"}
	for i, a := range ips {
		if _, err := s.Open(tok, ip(a), now.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	got := s.Friends()[0].IPs
	if len(got) != 3 {
		t.Fatalf("%d IPs, want 3", len(got))
	}
	for _, e := range got {
		if e.IP == ip(ips[0]) {
			t.Fatal("the oldest IP is still there")
		}
	}
	if s.Allowed(ip(ips[0]), now.Add(5*time.Minute)) {
		t.Fatal("the dropped IP is still allowed")
	}
	if !s.Allowed(ip(ips[3]), now.Add(5*time.Minute)) {
		t.Fatal("the newest IP isn't allowed")
	}
}

func TestRevocationScopeAndPersistence(t *testing.T) {
	s, path := newStore(t)
	token, f := invite(t, s, "2027-02-09")
	other, _ := invite(t, s, "2027-02-09")
	a, b, shared := ip("203.0.113.1"), ip("203.0.113.2"), ip("203.0.113.3")
	for _, addr := range []netip.Addr{a, b, shared} {
		if _, err := s.Open(token, addr, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Open(other, shared, now); err != nil {
		t.Fatal(err)
	}
	one, all := now.Add(time.Minute), now.Add(2*time.Minute)
	if err := s.RevokeIP(f.ID, a, one); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	if s.Allowed(a, one) || !s.Allowed(b, one) {
		t.Fatal("per-IP revoke did not persist")
	}
	if err := s.Revoke(f.ID, all); err != nil {
		t.Fatal(err)
	}
	s, err = OpenStore(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	if s.Allowed(a, all) || s.Allowed(b, all) || !s.Allowed(shared, all) {
		t.Fatal("revocation must close only this invite's grants")
	}
	for _, friend := range s.Friends() {
		if friend.ID != f.ID {
			continue
		}
		if friend.Status(all) != "revoked" || len(friend.IPs) != 3 {
			t.Fatal("expected revoked invite with preserved IP history")
		}
		for _, entry := range friend.IPs {
			want := all
			if entry.IP == a {
				want = one
			}
			if !entry.Until.Equal(want) {
				t.Errorf("%s closed at %v, want %v", entry.IP, entry.Until, want)
			}
		}
	}
}

func TestExpiredAndRevoked(t *testing.T) {
	s, _ := newStore(t)
	tok, f := invite(t, s, "2027-01-11")
	s.Open(tok, ip("203.0.113.7"), now)
	end := day("2027-01-11")
	if s.Friends()[0].Status(now) != "active" {
		t.Fatal("not active")
	}
	if _, ok := s.Lookup(tok, end); ok {
		t.Fatal("Lookup found an expired friend")
	}
	if s.Allowed(ip("203.0.113.7"), end) {
		t.Fatal("expired friend allowed")
	}
	if _, err := s.Open(tok, ip("203.0.113.7"), end); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open after expiry: %v", err)
	}
	if st := s.Friends()[0].Status(end); st != "expired" {
		t.Fatalf("Status = %q", st)
	}

	if err := s.Revoke(f.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Lookup(tok, now); ok {
		t.Fatal("Lookup found a revoked friend")
	}
	if s.Allowed(ip("203.0.113.7"), now.Add(time.Minute)) {
		t.Fatal("revoked friend allowed")
	}
	if _, err := s.Open(tok, ip("203.0.113.7"), now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open after revoke: %v", err)
	}
	if st := s.Friends()[0].Status(now); st != "revoked" {
		t.Fatalf("Status = %q", st)
	}
	if err := s.Revoke(999, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Revoke(999): %v", err)
	}
}

func TestDelete(t *testing.T) {
	s, _ := newStore(t)
	_, f := invite(t, s, "2027-02-09")
	if err := s.Delete(f.ID); err != nil {
		t.Fatal(err)
	}
	if len(s.Friends()) != 0 {
		t.Fatal("friend still listed")
	}
	if err := s.Delete(f.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Delete: %v", err)
	}
}

func TestPersistence(t *testing.T) {
	s, path := newStore(t)
	tok, f := invite(t, s, "2027-02-09")
	s.Open(tok, ip("203.0.113.7"), now)
	s2, err := OpenStore(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s2.Lookup(tok, now); !ok {
		t.Fatal("token lost on reload")
	}
	if !s2.Allowed(ip("203.0.113.7"), now.Add(time.Hour)) {
		t.Fatal("open IP lost on reload")
	}
	_, f2, err := s2.Invite("Bob", day("2027-02-09"), 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if f2.ID <= f.ID {
		t.Fatalf("new ID %d not above %d", f2.ID, f.ID)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("state file mode %v", fi.Mode().Perm())
	}
}

func TestMissingAndCorruptState(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(filepath.Join(dir, "absent.json"), 3)
	if err != nil || len(s.Friends()) != 0 {
		t.Fatalf("missing file: %v, %d friends", err, len(s.Friends()))
	}
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte(`{"`), 0o600)
	if _, err := OpenStore(bad, 3); err == nil {
		t.Fatal("corrupt file accepted")
	}
	if raw, _ := os.ReadFile(bad); string(raw) != `{"` {
		t.Fatalf("corrupt file changed: %q", raw)
	}
	nullFile := filepath.Join(dir, "null.json")
	os.WriteFile(nullFile, []byte("null"), 0o600)
	if _, err := OpenStore(nullFile, 3); err == nil {
		t.Fatal("JSON null state file accepted")
	}
	staleNext := filepath.Join(dir, "stale-next.json")
	os.WriteFile(staleNext, []byte(`{"next_id":1,"friends":[{"id":5,"name":"Alice","token_hash":"x","created":"2027-01-10T12:00:00Z","expires":"2027-02-09T12:00:00Z","window":86400000000000}]}`), 0o600)
	s2, err := OpenStore(staleNext, 3)
	if err != nil {
		t.Fatal(err)
	}
	_, f, err := s2.Invite("Bob", day("2027-02-09"), 24*time.Hour, now)
	if err != nil || f.ID <= 5 {
		t.Fatalf("new ID %d (err %v), want > 5", f.ID, err)
	}
}

func TestRevokePreservesOriginalTimestamp(t *testing.T) {
	s, _ := newStore(t)
	_, f := invite(t, s, "2027-02-09")
	first := now
	second := now.Add(time.Hour)
	if err := s.Revoke(f.ID, first); err != nil {
		t.Fatal(err)
	}
	if err := s.Revoke(f.ID, second); err != nil {
		t.Fatal(err)
	}
	got := s.Friends()[0].Revoked
	if got == nil || !got.Equal(first) {
		t.Fatalf("Revoked = %v, want original %v", got, first)
	}
}

func TestConcurrentOpens(t *testing.T) {
	s, path := newStore(t)
	tok, _ := invite(t, s, "2027-02-09")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			a := netip.AddrFrom4([4]byte{203, 0, 113, byte(1 + i%5)})
			if _, err := s.Open(tok, a, now.Add(time.Duration(i)*time.Second)); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if n := len(s.Friends()[0].IPs); n != 3 {
		t.Fatalf("%d IPs, want 3", n)
	}
	raw, _ := os.ReadFile(path)
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("state file isn't valid JSON: %v", err)
	}
}
