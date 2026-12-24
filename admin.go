package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type adminIP struct {
	IP            string
	Opened, Until time.Time
	Open          bool
}

type adminFriend struct {
	ID                         int
	Name, Expires, Status      string
	Window, Hours, ExpiryValue string
	OpenIPs                    int
	IPs                        []adminIP
}

type adminPage struct {
	Friends                 []adminFriend
	ExpandedID, NewID       int
	DefaultExpires, Now     string
	DefaultWindow           string // hours
	Name                    string
	NewLink, NewName, Error string
	CopyScript              template.JS
	ChangesScript           template.JS
}

//go:embed templates/copy.js
var copyScript string

//go:embed templates/changes.js
var changesScript string

// Only authorize the embedded helpers actually present on this admin page.
func renderAdmin(w http.ResponseWriter, status int, p adminPage) {
	policy := contentPolicy
	var sources []string
	allow := func(script string) template.JS {
		hash := sha256.Sum256([]byte(script))
		sources = append(sources, "'sha256-"+base64.StdEncoding.EncodeToString(hash[:])+"'")
		return template.JS(script)
	}
	if len(p.Friends) != 0 {
		p.ChangesScript = allow(changesScript)
		policy += "; connect-src 'self'"
	}
	if p.NewLink != "" {
		p.CopyScript = allow(copyScript)
	}
	if len(sources) != 0 {
		policy += "; script-src " + strings.Join(sources, " ")
	}
	w.Header().Set("Content-Security-Policy", policy)
	render(w, status, "admin.html", p)
}

// The IP, when present, is last so IPv6 addresses keep their colons.
func parseChange(value string) (inviteChange, error) {
	action, rest, _ := strings.Cut(value, ":")
	id, addr, hasIP := strings.Cut(rest, ":")
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return inviteChange{}, errors.New("invalid invite ID")
	}
	change := inviteChange{ID: n, Action: action}
	switch {
	case action == "ip" && hasIP:
		ip, err := netip.ParseAddr(addr)
		if err != nil || ip.Zone() != "" {
			return inviteChange{}, errors.New("invalid IP")
		}
		change.IP = ip.Unmap()
	case (action == "edit" || action == "delete" || action == "revoke") && !hasIP:
	default:
		return inviteChange{}, errors.New("invalid invite action")
	}
	return change, nil
}

type invalidEditError struct {
	name string
	err  error
}

func (e invalidEditError) Error() string { return e.err.Error() }

// Partial edits preserve untouched fields, including an already expired date.
func (change *inviteChange) readEdit(form url.Values, now time.Time) error {
	suffix := ":" + strconv.Itoa(change.ID)
	if key := "name" + suffix; form.Has(key) {
		change.Name = strings.TrimSpace(form.Get(key))
		if err := validateName(change.Name); err != nil {
			return err
		}
	}
	if key := "expires" + suffix; form.Has(key) {
		expires, err := ParseExpiry(form.Get(key))
		if err != nil {
			return err
		}
		if !expires.After(now) {
			return errors.New("choose an expiry in the future")
		}
		change.Expires = expires
	}
	if key := "window" + suffix; form.Has(key) {
		window, err := parseHours(form.Get(key))
		if err != nil {
			return err
		}
		if err := validateWindow(window); err != nil {
			return err
		}
		change.Window = window
	}
	if change.Name == "" && change.Expires.IsZero() && change.Window == 0 {
		return errors.New("no changes to this invite")
	}
	return nil
}

// AdminHandler serves the management page. It has no sign-in: keep its listener private.
func AdminHandler(s *Store, c Config) http.Handler {
	page := func(now time.Time) adminPage {
		p := adminPage{
			DefaultExpires: now.Add(c.DefaultExpiry).In(time.Local).Format(ExpiryLayout),
			Now:            now.In(time.Local).Format(ExpiryLayout),
			DefaultWindow:  strconv.FormatFloat(c.Window.Hours(), 'f', -1, 64),
		}
		for _, f := range s.Friends() {
			af := adminFriend{
				ID: f.ID, Name: f.Name, Status: f.Status(now),
				Expires:     f.Expires.Local().Format("2006-01-02 15:04"),
				ExpiryValue: f.Expires.Local().Format(ExpiryLayout),
				Window:      span(f.Window), Hours: strconv.FormatFloat(f.Window.Hours(), 'f', -1, 64),
			}
			for _, e := range f.IPs {
				open := af.Status == "active" && now.Before(e.Until)
				if open {
					af.OpenIPs++
				}
				af.IPs = append(af.IPs, adminIP{IP: e.IP.String(), Opened: e.Opened, Until: e.Until, Open: open})
			}
			p.Friends = append(p.Friends, af)
		}
		return p
	}

	// post guards every form: the browser's Origin must be the admin page's own, so another site
	// opened at home can't submit them.
	post := func(fn func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			origins := r.Header.Values("Origin")
			if len(origins) != 1 || origins[0] != c.AdminOrigin {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if !parseForm(w, r) {
				return
			}
			fn(w, r)
		}
	}

	friendAction := func(verb string, act func(id int, r *http.Request) error) http.HandlerFunc {
		return post(func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.Atoi(r.PathValue("id"))
			if err != nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if err := act(id, r); err != nil {
				if errors.Is(err, ErrNotFound) {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				log.Printf("%s friend=%d: %v", verb, id, err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			target := "/"
			if ip := r.PathValue("ip"); ip != "" {
				log.Printf("%s friend=%d ip=%s", verb, id, ip)
				target = fmt.Sprintf("/?open=%d#invite-%d", id, id)
			} else {
				log.Printf("%s friend=%d", verb, id)
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
		})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", notFound)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		p := page(c.Now())
		p.ExpandedID, _ = strconv.Atoi(r.URL.Query().Get("open"))
		renderAdmin(w, http.StatusOK, p)
	})
	mux.HandleFunc("POST /changes", post(func(w http.ResponseWriter, r *http.Request) {
		values := r.PostForm["change"]
		if len(values) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		now := c.Now()
		changes := make([]inviteChange, 0, len(values))
		for _, raw := range values {
			change, err := parseChange(raw)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if change.Action == "edit" {
				form := r.PostForm
				change.prepare = func(ch *inviteChange, f Friend) error {
					if err := ch.readEdit(form, now); err != nil {
						return invalidEditError{name: f.Name, err: err}
					}
					return nil
				}
			}
			changes = append(changes, change)
		}
		if err := s.applyChanges(changes, now); err != nil {
			var ie invalidEditError
			if errors.As(err, &ie) {
				http.Error(w, fmt.Sprintf("Can't apply changes for %s: %s.", ie.name, ie.err), http.StatusUnprocessableEntity)
				return
			}
			if errors.Is(err, ErrNotFound) {
				w.WriteHeader(http.StatusConflict)
				return
			}
			log.Printf("apply changes: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		for _, change := range changes {
			if change.Action == "ip" {
				log.Printf("revoked friend=%d ip=%s", change.ID, change.IP)
			} else {
				log.Printf("%s friend=%d", change.Action, change.ID)
			}
		}
		render(w, http.StatusOK, "invites", page(now))
	}))
	mux.HandleFunc("POST /invite", post(func(w http.ResponseWriter, r *http.Request) {
		now := c.Now()
		var token string
		var f Friend
		expires, err := ParseExpiry(r.PostForm.Get("expires"))
		var window time.Duration
		if err == nil {
			window, err = parseHours(r.PostForm.Get("window"))
		}
		if err == nil {
			token, f, err = s.Invite(r.PostForm.Get("name"), expires, window, now)
		}
		if err != nil {
			p := page(now)
			p.Name = r.PostForm.Get("name")
			if _, bad := ParseExpiry(r.PostForm.Get("expires")); bad == nil {
				p.DefaultExpires = r.PostForm.Get("expires")
			}
			p.DefaultWindow = r.PostForm.Get("window")
			p.Error = err.Error()
			renderAdmin(w, http.StatusBadRequest, p)
			return
		}
		log.Printf("invited friend=%d expires=%s window=%s", f.ID, f.Expires.Format(time.RFC3339), f.Window)
		p := page(now)
		p.NewName, p.NewLink = f.Name, strings.TrimRight(c.PublicURL, "/")+"/i/"+token
		p.NewID = f.ID
		renderAdmin(w, http.StatusOK, p)
	}))
	mux.HandleFunc("POST /friends/{id}/ips/{ip}/revoke", friendAction("revoked", func(id int, r *http.Request) error {
		ip, err := netip.ParseAddr(r.PathValue("ip"))
		if err != nil || ip.Zone() != "" {
			return ErrNotFound
		}
		return s.RevokeIP(id, ip.Unmap(), c.Now())
	}))
	mux.HandleFunc("POST /friends/{id}/revoke", friendAction("revoked", func(id int, _ *http.Request) error {
		return s.Revoke(id, c.Now())
	}))
	mux.HandleFunc("POST /friends/{id}/delete", friendAction("deleted", func(id int, _ *http.Request) error {
		return s.Delete(id)
	}))
	return secureAdmin(requireHost(c.AdminOrigin, mux))
}

// requireHost refuses requests for any host but origin's. Without it, a site can point its own
// name at the admin address (DNS rebinding) and read the page from the admin's browser.
func requireHost(origin string, next http.Handler) http.Handler {
	_, host, _ := strings.Cut(origin, "://")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Host, host) {
			http.Error(w, "This isn't the address set in --admin-origin.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// parseHours reads the form's tap window, a number of hours such as 24 or 0.5, to the second.
func parseHours(v string) (time.Duration, error) {
	h, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || math.IsNaN(h) || h <= 0 || h > MaxWindow.Hours() {
		return 0, errors.New("a tap must open access for 1 minute to 366 days (8784 hours)")
	}
	return time.Duration(h * float64(time.Hour)).Round(time.Second), nil
}
