# Configuration

sesame is configured with flags or environment variables. Only `--public-url` and
`--admin-origin` are required.

| Flag | Variable | Default | Description |
|---|---|---|---|
| `--public-url` | `SESAME_PUBLIC_URL` | (required) | Base of invite links, e.g. `https://sesame.example.org`. |
| `--admin-origin` | `SESAME_ADMIN_ORIGIN` | (required) | The admin page's [origin](#admin-origin), e.g. `https://sesame.lan`. |
| `--public-listen` | `SESAME_PUBLIC_LISTEN` | `127.0.0.1:8099` | Address for the invite pages and `/check`. |
| `--admin-listen` | `SESAME_ADMIN_LISTEN` | `127.0.0.1:8100` | Address for the admin page. |
| `--state` | `SESAME_STATE` | `/var/lib/sesame/state.json` | [State file](operations.md#the-state-file). Created on the first change, but its directory must exist. |
| `--window` | `SESAME_WINDOW` | `24h` | Prefilled [access duration](#access-duration-and-expiry) for new invites, 1m to 8784h. |
| `--max-ips` | `SESAME_MAX_IPS` | `3` | [IPs kept](#ips-per-invite) per invite. |
| `--default-expiry` | `SESAME_DEFAULT_EXPIRY` | `720h` | Prefilled [expiry](#access-duration-and-expiry) for new invites (30 days from now). |
| `--ip-header` | `SESAME_IP_HEADER` | `X-Forwarded-For` | [Header](#ip-header) holding the visitor's IP. |
| `--trusted-proxies` | `SESAME_TRUSTED_PROXIES` | `127.0.0.1,::1` | [Peers](#trusted-proxies) allowed to talk to sesame, as IPs or CIDRs. |
| `--allow-private` | `SESAME_ALLOW_PRIVATE` | `false` | Also open [private addresses](#private-addresses). |
| `--deny-status` | `SESAME_DENY_STATUS` | `404` | What `/check` answers for a closed IP, a 4xx status. Use `403` with nginx. |

## Flags and variables

A variable is `SESAME_` and the flag's name in capitals, with dashes as underscores. If you set
both, the flag takes precedence. An empty variable counts as unset.

| Type | How to write it |
|---|---|
| Duration | `90m`, `24h`, `720h`. There's no unit for days. |
| List | Separated by commas: `127.0.0.1,10.0.0.0/8`. You can also repeat the flag. |
| Boolean | `true` or `false` in a variable. The flag alone means `true`. |

Changes take effect when you restart sesame. Times use the local time zone, or `TZ` if you set
it.

## Admin origin

The admin origin is the address you open the admin page at: the scheme, the host, and the port
if it isn't the default one. It can't have a path.

sesame compares its host and port to the `Host` header of every request to the admin page, and
the whole origin to the `Origin` your browser sends with every form. It answers 403 if they
differ.

If your proxy changes the `Host` header, make it send the original one. nginx changes it by
default, so add this to the admin page's location:

```nginx
proxy_set_header Host $http_host;
```

`http://localhost:8100` and `http://127.0.0.1:8100` are different origins.

## Access duration and expiry

`--window` and `--default-expiry` only fill in the form for new invites. Existing invites keep
their own values.

## IPs per invite

If you lower `--max-ips`, an invite drops its extra IPs the next time someone opens a new one
with it.

## IP header

The header in `--ip-header` must be present once and contain exactly one IP, with no port.
Otherwise `/check` treats the visitor as closed, and the invite page says it can't read their IP
address.

Your proxy has to overwrite this header. See
[What your proxy has to do](reverse-proxy.md#what-your-proxy-has-to-do).

## Trusted proxies

sesame answers 403 to a connection from any address outside `--trusted-proxies`, on both
listeners. Setting it replaces the default, so keep `127.0.0.1` and `::1` if your proxy is on
the same machine.

Only list your proxy. sesame accepts any visitor IP sent from a trusted address.

## Private addresses

Without `--allow-private`, a tap from one of these addresses doesn't open it:

- Private: `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`
- Loopback and link-local: `127.0.0.0/8`, `::1`, `169.254.0.0/16`, `fe80::/10`
- Carrier NAT: `100.64.0.0/10`, which Tailscale also uses
- Unspecified: `0.0.0.0`, `::`

Leave it off for a public site. If your proxy sends its own address by mistake, a tap opens it
for every visitor. To give your LAN access, see
[Let your own network in](reverse-proxy.md#let-your-own-network-in).
