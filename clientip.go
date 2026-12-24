package main

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// ParseTrusted reads a comma-separated list of IPs or CIDRs.
func ParseTrusted(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			p = p.Masked()
			// RequireTrustedPeer unmaps IPv4-mapped IPv6 peers, so unmap matching prefixes too.
			if p.Addr().Is4In6() && p.Bits() >= 96 {
				p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96).Masked()
			}
			out = append(out, p)
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil || a.Zone() != "" {
			return nil, fmt.Errorf("not an IP or CIDR: %q", part)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

// RequireTrustedPeer answers 403 to any TCP peer outside trusted: only the reverse proxy may
// tell sesame who the visitor is.
func RequireTrustedPeer(trusted []netip.Prefix, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ap, err := netip.ParseAddrPort(r.RemoteAddr)
		if err == nil {
			peer := ap.Addr().Unmap()
			for _, p := range trusted {
				if p.Contains(peer) {
					next.ServeHTTP(w, r)
					return
				}
			}
		}
		w.WriteHeader(http.StatusForbidden)
	})
}

// HeaderIP is the visitor's address from header name: exactly one line holding exactly one IP.
func HeaderIP(h http.Header, name string) (netip.Addr, bool) {
	vals := h.Values(name)
	if len(vals) != 1 {
		return netip.Addr{}, false
	}
	a, err := netip.ParseAddr(strings.TrimSpace(vals[0]))
	if err != nil || a.Zone() != "" {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// IsLocal: an address no public listener should see a visitor come from (private, loopback,
// link-local, unspecified, multicast, carrier-grade NAT's shared range; fc00::/7 counts as private).
func IsLocal(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsUnspecified() || a.IsMulticast() || cgnat.Contains(a)
}
