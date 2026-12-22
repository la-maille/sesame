// sesame hands out personal invite links. Each tap on a link opens the visitor's IP for a
// while (24 hours by default), and a reverse proxy asks sesame, on each request to a guarded
// route, whether the visitor's IP is open. See README.md.
package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// version can be set at build time with -ldflags "-X main.version=...". See buildVersion.
var version string

// buildVersion is linked if it's set, or else the module version that go build takes from the git
// tag, without its "v".
func buildVersion(linked, module string) string {
	switch {
	case linked != "":
		return linked
	case module == "" || module == "(devel)":
		return "dev"
	}
	return strings.TrimPrefix(module, "v")
}

func currentVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return buildVersion(version, "")
	}
	return buildVersion(version, info.Main.Version)
}

const envPrefix = "SESAME_"

// envName is the environment variable that stands in for a flag: --public-url is
// SESAME_PUBLIC_URL.
func envName(flag string) string {
	return envPrefix + strings.ToUpper(strings.ReplaceAll(flag, "-", "_"))
}

// usageError is a mistake in the command line or the environment: exit status 2.
type usageError struct{ error }

type options struct {
	publicListen, adminListen, statePath string
	publicURL, adminOrigin, ipHeader     string
	trustedProxies                       []string
	window, defaultExpiry                time.Duration
	maxIPs, denyStatus                   int
	allowPrivate                         bool
}

func main() {
	log.SetFlags(0) // the journal adds the time
	err := newCommand(run).Execute()
	if err == nil {
		return
	}
	fmt.Fprintf(os.Stderr, "sesame: %v\n", err)
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprintln(os.Stderr, "Run 'sesame --help' for the options.")
		os.Exit(2)
	}
	os.Exit(1)
}

// newCommand builds the command line. start runs the servers; tests pass their own.
func newCommand(start func(options, Config, []netip.Prefix) error) *cobra.Command {
	var o options
	cmd := &cobra.Command{
		Use:   "sesame --public-url URL --admin-origin ORIGIN [flags]",
		Short: "A just-in-time IP allowlist for a reverse proxy",
		Long: `sesame is a just-in-time IP allowlist. It serves invite links. When someone taps the button
on an invite, their IP is allowed for the invite's access duration (--window by default). Your
reverse proxy asks /check on each request to a guarded route: 200 for an open IP, --deny-status
for anyone else.

sesame listens on two addresses: --public-listen serves the invite pages (/i/<token>) and
/check, --admin-listen serves the admin page. The admin page has no login. Keep it on your LAN
or VPN.

Every flag can also be set with an environment variable: SESAME_ and the flag name in capitals,
dashes as underscores (--public-url is SESAME_PUBLIC_URL). A flag on the command line wins over
its variable. Lists take commas (or repeat the flag), booleans take true or false.

Durations are Go durations: 90m, 24h, 720h. Times use the local time zone (TZ).`,
		Example: `  sesame --state ./state.json \
    --public-url https://sesame.example.org \
    --admin-origin https://sesame.lan

  SESAME_PUBLIC_URL=https://sesame.example.org \
  SESAME_ADMIN_ORIGIN=https://sesame.lan \
  SESAME_DENY_STATUS=403 SESAME_IP_HEADER=X-Real-IP sesame`,
		Version:       currentVersion(),
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := applyEnv(cmd.Flags()); err != nil {
				return usageError{err}
			}
			c, trusted, err := o.config()
			if err != nil {
				return usageError{err}
			}
			return start(o, c, trusted)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })

	f := cmd.Flags()
	f.SortFlags = false
	f.StringVar(&o.publicURL, "public-url", "",
		"base `url` of invite links, e.g. https://sesame.example.org (required)")
	f.StringVar(&o.adminOrigin, "admin-origin", "",
		"the admin page's `origin`, e.g. https://sesame.lan (required)")
	f.StringVar(&o.publicListen, "public-listen", "127.0.0.1:8099",
		"`address` for the invite pages and /check")
	f.StringVar(&o.adminListen, "admin-listen", "127.0.0.1:8100",
		"`address` for the admin page, which has no login")
	f.StringVar(&o.statePath, "state", "/var/lib/sesame/state.json",
		"state `file`, created if missing")
	f.DurationVar(&o.window, "window", 24*time.Hour,
		"prefilled access duration for new invites, 1m to 8784h")
	f.IntVar(&o.maxIPs, "max-ips", 3,
		"IPs kept per invite")
	f.DurationVar(&o.defaultExpiry, "default-expiry", 720*time.Hour,
		"prefilled expiry for new invites")
	f.StringVar(&o.ipHeader, "ip-header", "X-Forwarded-For",
		"`header` holding the visitor's IP; the proxy must overwrite it")
	f.StringSliceVar(&o.trustedProxies, "trusted-proxies", []string{"127.0.0.1", "::1"},
		"TCP peers allowed to connect, a `list` of IPs or CIDRs")
	f.BoolVar(&o.allowPrivate, "allow-private", false,
		"also open private, loopback, link-local and carrier-NAT addresses")
	f.IntVar(&o.denyStatus, "deny-status", 404,
		"/check's answer for a closed IP, a 4xx `status` (403 for nginx)")
	f.VisitAll(func(fl *pflag.Flag) {
		fl.Usage += fmt.Sprintf(" [$%s]", envName(fl.Name))
	})
	return cmd
}

// applyEnv sets each flag that is not on the command line from its environment variable. An
// empty variable counts as unset.
func applyEnv(fs *pflag.FlagSet) error {
	var err error
	fs.VisitAll(func(fl *pflag.Flag) {
		if err != nil || fl.Changed || fl.Name == "help" || fl.Name == "version" {
			return
		}
		name := envName(fl.Name)
		v := os.Getenv(name)
		if v == "" {
			return
		}
		if e := fs.Set(fl.Name, v); e != nil {
			err = fmt.Errorf("%s: %v", name, e)
		}
	})
	return err
}

// config checks the options and turns them into the handlers' Config.
func (o options) config() (Config, []netip.Prefix, error) {
	if o.publicURL == "" || o.adminOrigin == "" {
		return Config{}, nil, errors.New("--public-url and --admin-origin are required " +
			"(or " + envName("public-url") + " and " + envName("admin-origin") + ")")
	}
	if o.denyStatus < 400 || o.denyStatus > 499 {
		return Config{}, nil, errors.New("--deny-status must be a 4xx status")
	}
	if o.window < time.Minute || o.window > MaxWindow {
		return Config{}, nil, fmt.Errorf("--window must be between 1m and %s", MaxWindow)
	}
	if o.maxIPs < 1 || o.defaultExpiry <= 0 {
		return Config{}, nil, errors.New("--default-expiry must be positive, --max-ips at least 1")
	}
	origin, err := ParseOrigin(o.adminOrigin)
	if err != nil {
		return Config{}, nil, fmt.Errorf("--admin-origin: %v", err)
	}
	trusted, err := ParseTrusted(strings.Join(o.trustedProxies, ","))
	if err != nil {
		return Config{}, nil, fmt.Errorf("--trusted-proxies: %v", err)
	}
	if len(trusted) == 0 {
		return Config{}, nil, errors.New("--trusted-proxies must not be empty")
	}
	return Config{
		PublicURL: o.publicURL, AdminOrigin: origin, IPHeader: o.ipHeader,
		Window: o.window, DefaultExpiry: o.defaultExpiry, AllowPrivate: o.allowPrivate,
		DenyStatus: o.denyStatus,
		Now:        time.Now,
	}, trusted, nil
}

func run(o options, c Config, trusted []netip.Prefix) error {
	store, err := OpenStore(o.statePath, o.maxIPs)
	if err != nil {
		return err
	}
	errs := make(chan error, 2)
	serve := func(addr string, h http.Handler) {
		srv := &http.Server{Addr: addr, Handler: RequireTrustedPeer(trusted, h), ReadHeaderTimeout: 10 * time.Second}
		errs <- fmt.Errorf("%s: %w", addr, srv.ListenAndServe())
	}
	go serve(o.publicListen, PublicHandler(store, c))
	go serve(o.adminListen, AdminHandler(store, c))
	log.Printf("sesame: invite pages on %s, admin on %s", o.publicListen, o.adminListen)
	return <-errs
}
