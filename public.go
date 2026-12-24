package main

import (
	"errors"
	"log"
	"net/http"
	"net/netip"
	"time"
)

type friendPage struct {
	Name, Window string
	State        string // "ask", "done", "local" or "badip"
	IP           string
	Until        time.Time // zero: no open window for this connection
}

// PublicHandler serves the friends' links and the proxy's check. A GET never changes state.
func PublicHandler(s *Store, c Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", notFound)

	mux.HandleFunc("GET /check", func(w http.ResponseWriter, r *http.Request) {
		if a, ok := HeaderIP(r.Header, c.IPHeader); ok && s.Allowed(a, c.Now()) {
			w.WriteHeader(http.StatusOK)
			return
		}
		if c.DenyStatus != 0 {
			w.WriteHeader(c.DenyStatus)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	link := func(tap bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if tap && !parseForm(w, r) {
				return
			}
			now := c.Now()
			a, ipOK := HeaderIP(r.Header, c.IPHeader)
			f, ok := s.Lookup(r.PathValue("token"), now)
			if !ok {
				ipStr := "invalid"
				if ipOK {
					ipStr = a.String()
				}
				log.Printf("refused token ip=%s", ipStr)
				w.WriteHeader(http.StatusNotFound)
				return
			}
			p := friendPage{Name: f.Name, Window: span(f.Window), State: "ask"}
			switch {
			case !ipOK:
				p.State = "badip"
				render(w, http.StatusBadRequest, "friend.html", p)
				return
			case IsLocal(a) && !c.AllowPrivate:
				p.State = "local"
				render(w, http.StatusOK, "friend.html", p)
				return
			}
			p.IP = a.String()
			if !tap {
				p.Until = openUntil(f, a, now)
				render(w, http.StatusOK, "friend.html", p)
				return
			}
			until, err := s.Open(r.PathValue("token"), a, now)
			if errors.Is(err, ErrNotFound) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if err != nil {
				log.Printf("open friend=%d ip=%s: %v", f.ID, a, err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			log.Printf("opened friend=%d ip=%s until=%s", f.ID, a, until.Format(time.RFC3339))
			p.State, p.Until = "done", until
			render(w, http.StatusOK, "friend.html", p)
		}
	}
	mux.HandleFunc("GET /i/{token}", link(false))
	mux.HandleFunc("POST /i/{token}", link(true))
	return secure(mux)
}

// openUntil is when a's window for f ends, or zero if it isn't open.
func openUntil(f Friend, a netip.Addr, now time.Time) time.Time {
	for _, e := range f.IPs {
		if e.IP == a && now.Before(e.Until) {
			return e.Until
		}
	}
	return time.Time{}
}
