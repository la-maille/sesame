package main

import (
	"fmt"
	"net/url"
	"strings"
)

// ParseOrigin turns --admin-origin into the exact form a browser sends in its Origin header
// (scheme://host[:port], lower case, no path or default port), so a trailing slash or default
// port can't make every admin request 403.
func ParseOrigin(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || (u.Path != "" && u.Path != "/") || strings.ContainsAny(s, "?#") {
		return "", fmt.Errorf("not an origin (scheme://host[:port]): %q", s)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Host)
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		host = strings.TrimSuffix(host, ":"+port)
	}
	return scheme + "://" + host, nil
}
