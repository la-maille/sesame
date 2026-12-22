package main

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// parse runs the command line with args and returns what it would start with.
func parse(t *testing.T, args ...string) (options, Config, error) {
	t.Helper()
	var o options
	var c Config
	cmd := newCommand(func(got options, gotC Config, _ []netip.Prefix) error {
		o, c = got, gotC
		return nil
	})
	cmd.SetArgs(args)
	err := cmd.Execute()
	return o, c, err
}

func TestFlagsRequired(t *testing.T) {
	_, _, err := parse(t)
	var ue usageError
	if !errors.As(err, &ue) || !strings.Contains(err.Error(), "SESAME_PUBLIC_URL") {
		t.Fatalf("got %v, want a usage error naming SESAME_PUBLIC_URL", err)
	}
}

func TestFlagsDoubleDash(t *testing.T) {
	o, c, err := parse(t, "--public-url", "https://s.example.org", "--admin-origin=https://s.lan",
		"--window", "2h", "--trusted-proxies", "10.0.0.1", "--trusted-proxies", "10.0.0.2", "--allow-private")
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "https://s.example.org" || c.AdminOrigin != "https://s.lan" || c.Window != 2*time.Hour || !c.AllowPrivate {
		t.Fatalf("config %+v", c)
	}
	if strings.Join(o.trustedProxies, ",") != "10.0.0.1,10.0.0.2" {
		t.Fatalf("trusted proxies %v", o.trustedProxies)
	}
}

func TestFlagsEnv(t *testing.T) {
	t.Setenv("SESAME_PUBLIC_URL", "https://env.example.org")
	t.Setenv("SESAME_ADMIN_ORIGIN", "https://env.lan")
	t.Setenv("SESAME_WINDOW", "3h")
	t.Setenv("SESAME_TRUSTED_PROXIES", "10.0.0.1,10.0.0.0/8")
	t.Setenv("SESAME_ALLOW_PRIVATE", "true")
	t.Setenv("SESAME_DENY_STATUS", "403")
	t.Setenv("SESAME_MAX_IPS", "") // empty: the default stays
	o, c, err := parse(t, "--window", "1h")
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "https://env.example.org" || c.AdminOrigin != "https://env.lan" || !c.AllowPrivate || c.DenyStatus != 403 {
		t.Fatalf("config %+v", c)
	}
	if c.Window != time.Hour {
		t.Fatalf("window %v: the flag must win over SESAME_WINDOW", c.Window)
	}
	if o.maxIPs != 3 || strings.Join(o.trustedProxies, ",") != "10.0.0.1,10.0.0.0/8" {
		t.Fatalf("options %+v", o)
	}
}

func TestFlagsBadEnv(t *testing.T) {
	t.Setenv("SESAME_WINDOW", "soon")
	_, _, err := parse(t, "--public-url", "https://s.example.org", "--admin-origin", "https://s.lan")
	var ue usageError
	if !errors.As(err, &ue) || !strings.Contains(err.Error(), "SESAME_WINDOW") {
		t.Fatalf("got %v, want a usage error naming SESAME_WINDOW", err)
	}
}

func TestFlagsSingleDashRefused(t *testing.T) {
	_, _, err := parse(t, "-public-url", "https://s.example.org")
	var ue usageError
	if !errors.As(err, &ue) {
		t.Fatalf("got %v, want a usage error", err)
	}
}

func TestBuildVersion(t *testing.T) {
	for _, tc := range []struct{ linked, module, want string }{
		{"0.1.0", "v0.2.0", "0.1.0"}, // set with -ldflags, as the Nix package does
		{"", "v0.1.0", "0.1.0"},      // go build in a checkout of the tag
		{"", "v0.1.1-0.20270110130000-0123456789ab+dirty", "0.1.1-0.20270110130000-0123456789ab+dirty"},
		{"", "(devel)", "dev"},
		{"", "", "dev"},
	} {
		if got := buildVersion(tc.linked, tc.module); got != tc.want {
			t.Errorf("buildVersion(%q, %q) = %q, want %q", tc.linked, tc.module, got, tc.want)
		}
	}
}
