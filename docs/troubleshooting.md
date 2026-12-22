# Troubleshooting

To find out whether a problem comes from the proxy or from sesame, start with
[Check an IP](#check-an-ip).

## Check an IP

On the server, with the visitor's IP and your `--ip-header`:

```sh
curl -i -H 'X-Forwarded-For: 203.0.113.7' http://127.0.0.1:8099/check
```

| Answer | Meaning |
|---|---|
| 200 | The IP is open. If the visitor is still refused, the proxy sends sesame a different IP. |
| 404, or your `--deny-status` | The IP is closed. |
| 403 with an empty page | You're not in `--trusted-proxies`, or `403` is your `--deny-status`. |
| Connection refused | sesame isn't running, or listens on another address. |

The admin page shows each invite's IPs and which are open.

## Guarded routes

### Still a 404 after "Access open"

The app sees a different IP from the one that was opened. Compare the IP on the invite page with
the one in your proxy's log for the app. The usual causes are:

- The person switched between Wi-Fi and mobile data. They have to open the link again and tap
  the button.
- One name uses IPv4 and the other IPv6. Publish only A or only AAAA records, for sesame and for
  every guarded app.
- A VPN or iCloud Private Relay changes the IP for one site and not the other. Turn it off.
- They have more devices or networks than `--max-ips`, so a newer IP replaced theirs.

If access worked and then stopped, the access duration has ended. They have to tap the button
again.

### nginx answers 500

nginx got a status from `/check` that it doesn't accept. Run sesame with `--deny-status 403`. If
it's already set, check that sesame is running.

### A guarded route is open to everyone

Request the app from a closed IP that isn't on your network. If it loads:

- The route isn't guarded. Check that the `forward_auth`, `auth_request` or middleware applies
  to that site and path.
- Someone opened the IP of your CDN or proxy. Look for it on the admin page, revoke it, then see
  [Behind a CDN or another proxy](reverse-proxy.md#behind-a-cdn-or-another-proxy).

### Devices on your own network get a 404

sesame ignores private IPs. See
[Let your own network in](reverse-proxy.md#let-your-own-network-in).

## Invite page

### sesame can't read your IP address

The header in `--ip-header` is missing, sent twice, or holds more than one IP.

- With nginx, set `X-Real-IP` in the `/i/` location and run sesame with `--ip-header X-Real-IP`.
- With Caddy, `trusted_proxies` makes it add to `X-Forwarded-For`. See
  [Behind a CDN or another proxy](reverse-proxy.md#behind-a-cdn-or-another-proxy).

### You're on a local network

sesame got a private IP. If the person is on your network, this is expected. They can turn Wi-Fi
off, or you can [let your network in](reverse-proxy.md#let-your-own-network-in).

If they are on another network, your proxy sees an internal address instead of theirs. This
happens when the proxy runs in a container behind NAT. Give it the host's network, or fix the
forwarding so it gets the real IP.

### The link answers 404

If sesame's log shows `refused token`, the invite has expired, was revoked or was deleted, or
the link is incomplete.

If the log shows nothing, the request didn't reach sesame. Check that the proxy sends `/i/*` to
the public listener.

## Admin page

### This isn't the address set in --admin-origin

The page answers 403 with this message when the host or port in your browser isn't the one in
`--admin-origin`. `localhost` and `127.0.0.1` are different hosts.

If the address is right, your proxy changes the `Host` header. See
[Admin origin](configuration.md#admin-origin).

### The page is an empty 403

The proxy or your computer isn't in `--trusted-proxies`.

### Forms answer 403

The scheme in `--admin-origin` isn't the one in your browser, such as `http` instead of `https`.
Apply changes doesn't show the 403. It says "Changes couldn't be saved".

### The page times out on NixOS

The unit only accepts traffic from `trustedProxies`. Add your address there, or open the page
through your proxy.

### `no such file or directory` when you create an invite

The directory for `--state` doesn't exist. Create it, and make sure sesame can write to it.

### An invite or IP has changed

Something you were changing was deleted or replaced after you loaded the page. Nothing was
saved. Reset, refresh the page and make your changes again.

### Changes couldn't be saved

Look for `apply changes:` in sesame's log. The reason is after it, and is usually a full disk or
a directory sesame can't write to.

If the log shows nothing, sesame probably refused the request. See
[Forms answer 403](#forms-answer-403).

### Couldn't confirm the changes

The connection failed, or your proxy redirected the request to its own login. The changes may
have been saved. Refresh the page and check.

## sesame doesn't start

| Message | Fix |
|---|---|
| `--public-url and --admin-origin are required` | Set both, as flags or variables. |
| `--admin-origin: not an origin` | Use only the scheme, host and port, like `https://sesame.lan`. |
| `--deny-status must be a 4xx status` | Use `404`, or `403` for nginx. |
| `--trusted-proxies: not an IP or CIDR` | Use addresses, not hostnames. |
| `bind: address already in use` | Another program, or another sesame, uses that port. |
| `bind: cannot assign requested address` | The machine doesn't have the address in `--public-listen` or `--admin-listen`. |
| `state.json: permission denied` | The file belongs to another user. Fix its owner as in [Restore](operations.md#restore). |
| `state.json: invalid character` or `unexpected end of JSON input` | The file is corrupt or empty. [Restore a backup](operations.md#restore). |
