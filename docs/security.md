# Security

sesame controls which IPs can reach your apps. It doesn't identify the people who use an IP, so
keep the login on every app you guard.

## What an open IP gives access to

An open IP can reach every guarded route. You can't limit an invite to one app.

Everyone who shares the IP has the same access. On Wi-Fi, this is the household or office. On
mobile data, it often includes other customers of the carrier. Set a short access duration for
people on shared networks.

## The link

Anyone who has the link can open their own IP with it, until the invite expires or you revoke
it. Send it privately.

The URL contains the token. Turn off your proxy's access log for `/i/*`, as in the
[Reverse proxy](reverse-proxy.md) examples.

If a link leaks, revoke the invite. This closes every IP opened with it.

## Protect the admin page

**The admin page has no login.** Anyone who can reach it can create invites. Use one of these
setups:

| Setup | How |
|---|---|
| SSH tunnel | Keep the default `--admin-listen`. Run `ssh -L 8100:127.0.0.1:8100 you@server` and set `--admin-origin http://localhost:8100`. |
| LAN or VPN only | Put it behind your proxy on a private name, and refuse other addresses. |
| Your proxy's login | Put it behind your proxy, and require the proxy's own authentication. |

For the LAN, with Caddy and `--admin-origin https://sesame.lan`:

```caddyfile
sesame.lan {
	tls internal
	@lan remote_ip private_ranges
	handle @lan {
		reverse_proxy 127.0.0.1:8100
	}
	handle {
		respond 404
	}
}
```

Your devices have to resolve `sesame.lan` to the server and trust Caddy's local certificate. If
your VPN uses addresses outside the private ranges, such as Tailscale's `100.64.0.0/10`, add
them after `private_ranges`.

With another proxy, check that it passes on the `Host` header. See
[Admin origin](configuration.md#admin-origin).

Keep the `remote_ip` rule. If the same Caddy is reachable from the internet, anyone can send it
a request for `sesame.lan`.

## Forged IPs

sesame uses the IP your proxy sends. If a visitor can set that header, they can reach your apps
by sending an open IP. [Test your proxy](reverse-proxy.md#test-it) after setup.

`--trusted-proxies` limits which addresses can connect to sesame. Don't add a range that
includes machines you don't control.

## When access ends

sesame checks each request as it arrives. When an IP closes, the next request is refused, but a
download or WebSocket that's already open continues until it ends.

If you only guard an app's sign-in page, people who are signed in stay signed in. To end their
access, also end their session in the app.

## If sesame is down

Guarded routes stay closed, and visitors get an error from your proxy. Open IPs are kept.

## What sesame stores

The state file has each invite's name, dates and last IPs, and a SHA-256 hash of its token. The
links can't be recovered from it, but it shows who you invited and the IPs they used.

The log contains IPs and invite numbers, but no names or tokens.
