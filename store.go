package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ErrNotFound: no such friend or IP, or (for a token) not an active friend.
var ErrNotFound = errors.New("not found")

// OpenIP is one address a friend opened, and until when it stays open.
type OpenIP struct {
	IP     netip.Addr `json:"ip"`
	Opened time.Time  `json:"opened"`
	Until  time.Time  `json:"until"`
}

// Friend is one invitation.
type Friend struct {
	ID        int           `json:"id"`
	Name      string        `json:"name"`
	TokenHash string        `json:"token_hash"`
	Created   time.Time     `json:"created"`
	Expires   time.Time     `json:"expires"` // access ends at this instant
	Window    time.Duration `json:"window"`  // how long a tap opens an IP
	Revoked   *time.Time    `json:"revoked"`
	IPs       []OpenIP      `json:"ips"`
}

// MaxWindow is the longest tap window an invite can have.
const MaxWindow = 366 * 24 * time.Hour

// Status is "revoked", "expired" or "active".
func (f Friend) Status(now time.Time) string {
	if f.Revoked != nil {
		return "revoked"
	}
	if !now.Before(f.Expires) {
		return "expired"
	}
	return "active"
}

// ExpiryLayout is how the admin form sends an expiry: a datetime-local value, local time.
const ExpiryLayout = "2006-01-02T15:04"

// ParseExpiry reads an ExpiryLayout value in local time. A time the clocks skip when they go
// forward is refused rather than moved.
func ParseExpiry(v string) (time.Time, error) {
	t, err := time.ParseInLocation(ExpiryLayout, v, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("not a date and time (YYYY-MM-DDTHH:MM): %q", v)
	}
	if t.Format(ExpiryLayout) != v {
		return time.Time{}, fmt.Errorf("%s doesn't exist here: the clocks skip it", strings.Replace(v, "T", " ", 1))
	}
	return t, nil
}

type state struct {
	NextID  int      `json:"next_id"`
	Friends []Friend `json:"friends"`
}

// Store holds every friend in memory and rewrites the state file after each change.
type Store struct {
	mu     sync.Mutex
	path   string
	maxIPs int
	st     state
}

// OpenStore loads path. A missing file is an empty store; an unreadable or corrupt one is an
// error, and the file is left alone.
func OpenStore(path string, maxIPs int) (*Store, error) {
	s := &Store{path: path, maxIPs: maxIPs, st: state{NextID: 1}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, fmt.Errorf("%s: expected a JSON object, got null", path)
	}
	if err := json.Unmarshal(raw, &s.st); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if s.st.NextID < 1 {
		s.st.NextID = 1
	}
	for _, f := range s.st.Friends {
		if f.ID >= s.st.NextID {
			s.st.NextID = f.ID + 1
		}
	}
	return s, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// change applies fn to the state and saves it. If fn or the save fails, the state is put back.
func (s *Store) change(fn func() error) error {
	prev, err := json.Marshal(s.st)
	if err != nil {
		return err
	}
	if err := fn(); err != nil {
		s.restore(prev)
		return err
	}
	if err := s.save(); err != nil {
		s.restore(prev)
		return err
	}
	return nil
}

func (s *Store) restore(prev []byte) {
	var st state
	if json.Unmarshal(prev, &st) == nil {
		s.st = st
	}
}

func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.st, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	f, err := os.CreateTemp(dir, ".state-*") // 0600
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op once renamed
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

func validateName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return errors.New("a name of 1 to 100 characters is needed")
	}
	return nil
}

func validateWindow(window time.Duration) error {
	if window < time.Minute || window > MaxWindow {
		return errors.New("a tap must open access for 1 minute to 366 days")
	}
	return nil
}

// Invite adds a friend whose access ends at expires and whose taps open an IP for window, and
// returns their token, which is never stored.
func (s *Store) Invite(name string, expires time.Time, window time.Duration, now time.Time) (string, Friend, error) {
	name = strings.TrimSpace(name)
	if err := validateName(name); err != nil {
		return "", Friend{}, err
	}
	if !expires.After(now) {
		return "", Friend{}, errors.New("the expiry is in the past")
	}
	if err := validateWindow(window); err != nil {
		return "", Friend{}, err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", Friend{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)

	s.mu.Lock()
	defer s.mu.Unlock()
	var f Friend
	err := s.change(func() error {
		f = Friend{ID: s.st.NextID, Name: name, TokenHash: hashToken(token), Created: now, Expires: expires, Window: window}
		s.st.NextID++
		s.st.Friends = append(s.st.Friends, f)
		return nil
	})
	if err != nil {
		return "", Friend{}, err
	}
	return token, f, nil
}

// active finds the active friend holding token. Callers hold s.mu.
func (s *Store) active(token string, now time.Time) (*Friend, time.Time) {
	h := hashToken(token)
	for i := range s.st.Friends {
		f := &s.st.Friends[i]
		if subtle.ConstantTimeCompare([]byte(f.TokenHash), []byte(h)) != 1 || f.Status(now) != "active" {
			continue
		}
		return f, f.Expires
	}
	return nil, time.Time{}
}

// Lookup returns the active friend holding token.
func (s *Store) Lookup(token string, now time.Time) (Friend, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, _ := s.active(token, now)
	if f == nil {
		return Friend{}, false
	}
	return copyFriend(*f), true
}

// Open opens ip for the friend holding token, and returns until when.
func (s *Store) Open(token string, ip netip.Addr, now time.Time) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var until time.Time
	err := s.change(func() error {
		f, end := s.active(token, now)
		if f == nil {
			return ErrNotFound
		}
		until = now.Add(f.Window)
		if until.After(end) {
			until = end
		}
		for i := range f.IPs {
			if f.IPs[i].IP == ip {
				f.IPs[i].Opened, f.IPs[i].Until = now, until
				return nil
			}
		}
		f.IPs = append(f.IPs, OpenIP{IP: ip, Opened: now, Until: until})
		for len(f.IPs) > s.maxIPs {
			oldest := 0
			for i := range f.IPs {
				if f.IPs[i].Opened.Before(f.IPs[oldest].Opened) {
					oldest = i
				}
			}
			f.IPs = append(f.IPs[:oldest], f.IPs[oldest+1:]...)
		}
		return nil
	})
	return until, err
}

// Allowed reports whether ip is open for an active friend.
func (s *Store) Allowed(ip netip.Addr, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.st.Friends {
		if f.Status(now) != "active" {
			continue
		}
		for _, e := range f.IPs {
			if e.IP == ip && now.Before(e.Until) {
				return true
			}
		}
	}
	return false
}

func (s *Store) index(id int) int {
	for i, f := range s.st.Friends {
		if f.ID == id {
			return i
		}
	}
	return -1
}

type inviteChange struct {
	ID     int
	Action string // "edit", "ip", "revoke" or "delete"
	IP     netip.Addr
	// Only changed fields are sent. Zero values leave the stored field alone.
	Name    string
	Expires time.Time
	Window  time.Duration
	// If set, prepare runs under s.mu after confirming the target invite exists.
	prepare func(c *inviteChange, f Friend) error
}

// applyChanges saves the whole batch once. A missing target, prepare error, or failed save
// rolls back every edit, including deletions.
func (s *Store) applyChanges(changes []inviteChange, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.change(func() error {
		for _, change := range changes {
			i := s.index(change.ID)
			if i < 0 {
				return ErrNotFound
			}
			f := &s.st.Friends[i]
			if change.prepare != nil {
				if err := change.prepare(&change, copyFriend(*f)); err != nil {
					return err
				}
			}
			switch change.Action {
			case "edit":
				if change.Name != "" {
					f.Name = change.Name
				}
				if change.Window != 0 {
					f.Window = change.Window
				}
				if !change.Expires.IsZero() {
					f.Expires = change.Expires
					// A later expiry never extends or reopens an existing grant.
					for j := range f.IPs {
						f.IPs[j].close(f.Expires)
					}
				}
			case "delete":
				s.st.Friends = append(s.st.Friends[:i], s.st.Friends[i+1:]...)
			case "revoke":
				if f.Revoked == nil {
					t := now
					f.Revoked = &t
				}
				for j := range f.IPs {
					f.IPs[j].close(now)
				}
			case "ip":
				found := false
				for j := range f.IPs {
					if f.IPs[j].IP == change.IP {
						f.IPs[j].close(now)
						found = true
						break
					}
				}
				if !found {
					return ErrNotFound
				}
			default:
				return fmt.Errorf("unknown invite action %q", change.Action)
			}
		}
		return nil
	})
}

func (e *OpenIP) close(now time.Time) {
	if now.Before(e.Until) {
		e.Until = now
	}
}

// RevokeIP closes one address on this invite. A later tap can open it again.
func (s *Store) RevokeIP(id int, ip netip.Addr, now time.Time) error {
	return s.applyChanges([]inviteChange{{ID: id, Action: "ip", IP: ip}}, now)
}

// Revoke disables the invite and closes all its open IPs.
func (s *Store) Revoke(id int, now time.Time) error {
	return s.applyChanges([]inviteChange{{ID: id, Action: "revoke"}}, now)
}

// Delete removes a friend and their IPs.
func (s *Store) Delete(id int) error {
	return s.applyChanges([]inviteChange{{ID: id, Action: "delete"}}, time.Time{})
}

// Friends returns a copy of every friend, newest first.
func (s *Store) Friends() []Friend {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Friend, len(s.st.Friends))
	for i, f := range s.st.Friends {
		out[i] = copyFriend(f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Created.Equal(out[j].Created) {
			return out[i].Created.After(out[j].Created)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

func copyFriend(f Friend) Friend {
	f.IPs = append([]OpenIP(nil), f.IPs...)
	if f.Revoked != nil {
		t := *f.Revoked
		f.Revoked = &t
	}
	return f
}
