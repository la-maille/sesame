package main

import (
	"embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"time"
)

// Config is what both handlers need from the flags.
type Config struct {
	PublicURL, AdminOrigin, IPHeader string
	Window, DefaultExpiry            time.Duration
	AllowPrivate                     bool
	DenyStatus                       int // /check's answer for a closed IP; 0 means 404
	Now                              func() time.Time
}

//go:embed templates/*.html
var templateFS embed.FS

var pages = template.Must(template.New("").Funcs(template.FuncMap{"when": when}).ParseFS(templateFS, "templates/*.html"))

// secure sets the headers every friends' page carries. no-referrer keeps the token in the URL
// out of any request the page makes.
func secure(next http.Handler) http.Handler { return secureWith("no-referrer", next) }

// secureAdmin is secure for the admin page, whose forms need the browser to send its Origin: with
// no-referrer, browsers send "Origin: null" on a form POST (Fetch standard), and the check refuses.
func secureAdmin(next http.Handler) http.Handler { return secureWith("same-origin", next) }

const contentPolicy = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'"

func secureWith(referrerPolicy string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentPolicy)
		h.Set("Referrer-Policy", referrerPolicy)
		h.Set("Cache-Control", "no-store")
		h.Set("X-Robots-Tag", "noindex")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

const maxBody = 64 << 10

func limitBody(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
}

// parseForm reads a POST form under the body limit, answering 413 or 400 itself on failure.
func parseForm(w http.ResponseWriter, r *http.Request) bool {
	limitBody(w, r)
	if err := r.ParseForm(); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
		} else {
			w.WriteHeader(http.StatusBadRequest)
		}
		return false
	}
	return true
}

func notFound(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) }

func render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := pages.ExecuteTemplate(w, name, data); err != nil {
		fmt.Fprintf(w, "<p>page error</p>")
	}
}

// when is how times are shown: local time, "Mon 2 Jan 15:04".
func when(t time.Time) string { return t.In(time.Local).Format("Mon 2 Jan 15:04") }

// span says a window in words: "24 hours", "3 days", "1 hour 30 minutes".
func span(d time.Duration) string {
	count := func(n time.Duration, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", n, unit)
	}
	const day = 24 * time.Hour
	switch {
	case d > day && d%day == 0:
		return count(d/day, "day")
	case d%time.Hour == 0:
		return count(d/time.Hour, "hour")
	case d%time.Minute != 0:
		return d.String()
	case d < time.Hour:
		return count(d/time.Minute, "minute")
	}
	return count(d/time.Hour, "hour") + " " + count(d%time.Hour/time.Minute, "minute")
}
