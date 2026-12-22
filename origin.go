package main

import (
	"fmt"
	"net/url"
	"strings"
)

// ParseOrigin turns -admin-origin into the exact form a browser sends in its Origin header
// (scheme://host[:port], lower case, no path), so a trailing slash can't make every admin form 403.
func ParseOrigin(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("not an origin (scheme://host[:port]): %q", s)
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), nil
}
