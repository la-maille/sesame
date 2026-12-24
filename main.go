// sesame hands out personal invite links. Each tap on a link opens the visitor's IP for a
// while (24 hours by default), and a reverse proxy asks sesame, on each request to a guarded
// route, whether the visitor's IP is open. See README.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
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
	if err := validatePublicURL(o.publicURL); err != nil {
		return Config{}, nil, fmt.Errorf("--public-url: %v", err)
	}
	if !validHeaderName(o.ipHeader) {
		return Config{}, nil, fmt.Errorf("--ip-header: invalid HTTP header name %q", o.ipHeader)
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

// validatePublicURL accepts an http or https base URL with a host and no userinfo, query, or fragment.
func validatePublicURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || strings.ContainsAny(s, "?#") {
		return fmt.Errorf("not an http or https URL: %q", s)
	}
	return nil
}

// validHeaderName checks that name is a non-empty RFC 9110 HTTP field name token.
func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		isSymbol := strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
		if !isAlphaNum && !isSymbol {
			return false
		}
	}
	return true
}

func run(o options, c Config, trusted []netip.Prefix) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runServers(ctx, o, c, trusted)
}

func runServers(ctx context.Context, o options, c Config, trusted []netip.Prefix) error {
	store, err := OpenStore(o.statePath, o.maxIPs)
	if err != nil {
		return err
	}
	pubLn, err := net.Listen("tcp", o.publicListen)
	if err != nil {
		return fmt.Errorf("%s: %w", o.publicListen, err)
	}
	admLn, err := net.Listen("tcp", o.adminListen)
	if err != nil {
		pubLn.Close()
		return fmt.Errorf("%s: %w", o.adminListen, err)
	}

	newServer := func(h http.Handler) *http.Server {
		return &http.Server{
			Handler:           RequireTrustedPeer(trusted, h),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
	}
	targets := []struct {
		addr string
		ln   net.Listener
		srv  *http.Server
	}{
		{o.publicListen, pubLn, newServer(PublicHandler(store, c))},
		{o.adminListen, admLn, newServer(AdminHandler(store, c))},
	}

	errs := make(chan error, len(targets))
	var wg sync.WaitGroup
	for _, t := range targets {
		wg.Add(1)
		go func(addr string, ln net.Listener, srv *http.Server) {
			defer wg.Done()
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errs <- fmt.Errorf("%s: %w", addr, err)
			}
		}(t.addr, t.ln, t.srv)
	}
	log.Printf("sesame: invite pages on %s, admin on %s", pubLn.Addr(), admLn.Addr())

	var serveErr error
	select {
	case serveErr = <-errs:
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var swg sync.WaitGroup
	for _, t := range targets {
		swg.Add(1)
		go func(srv *http.Server) {
			defer swg.Done()
			if err := srv.Shutdown(shutdownCtx); err != nil {
				_ = srv.Close()
			}
		}(t.srv)
	}
	swg.Wait()
	wg.Wait()
	return serveErr
}
