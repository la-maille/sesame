# sesame

[AIL 4](https://danielmiessler.com/blog/ai-influence-level-ail)

sesame is a just-in-time IP allowlist. You create an invite link and send it to the person you
want to give access to. When they tap the button on it, their IP can reach the routes you guard
with your reverse proxy.

sesame is one Go binary, and it keeps its state in a JSON file.

The name stands for "Sas d'Entrée Sécurisé par Adresses Momentanément Enregistrées", French for
"secure entry airlock using temporarily registered addresses".

<img src="docs/images/admin.png" width="800" alt="The admin page, with a form to create an invite and the list of invites and their IPs">

## How invites work

The person you invite sees this page when they open the link:

<img src="docs/images/invite.png" width="440" alt="The invite page, with the visitor's IP and the Open access button">

- Each invite has a name and an expiry date and time. When it expires, its link stops working
  and its open IPs are closed.
- Tapping the button opens the visitor's IP for the invite's access duration. The default is 24
  hours, and you can set another value for each invite. Tapping again restarts the duration.
- Each invite keeps the last 3 IPs it opened. Opening another one closes the oldest.
- You can edit the name, expiry and access duration without changing the link. An earlier expiry
  also applies to IPs that are already open. A new access duration applies from the next tap.
- Setting a future expiry on an expired invite makes its link work again. A revoked invite
  can't be restored.
- Revoking an IP closes it for that invite. The visitor can open it again with the link.
- Revoking an invite disables its link and closes its IPs. It doesn't affect other invites.
- Opening the link doesn't open an IP, so link previews in chat apps have no effect.
- Private, loopback, link-local and carrier-NAT IPs are ignored unless you set
  `--allow-private`.

## Quick start

Building needs Go 1.27 or newer.

```sh
go build -o sesame .
./sesame --state ./state.json \
  --public-url https://sesame.example.org \
  --admin-origin https://sesame.lan
```

sesame listens on two addresses:

| Listener | Default | Serves |
|---|---|---|
| public | `127.0.0.1:8099` | `/i/<token>` (the invite page) and `/check` (for your proxy) |
| admin | `127.0.0.1:8100` | the admin page |

**The admin page has no login.** Keep it on your LAN or VPN, and expose only `/i/*` to the
internet. Open the admin page at the address set in `--admin-origin`. Any other address
returns a 403.

An invite's link is only shown once, when you create it.

Next, [set up your reverse proxy](docs/reverse-proxy.md).
[Getting started](docs/getting-started.md) covers the whole setup step by step.

## Documentation

| Page | Covers |
|---|---|
| [Getting started](docs/getting-started.md) | First setup with Caddy, step by step |
| [Install](docs/install.md) | Binaries, systemd, Docker, NixOS |
| [Reverse proxy](docs/reverse-proxy.md) | Caddy, nginx, Traefik, CDNs, and how to test your setup |
| [Invites](docs/invites.md) | Create, edit, renew and revoke, and what visitors see |
| [Configuration](docs/configuration.md) | Flags and environment variables |
| [Security](docs/security.md) | What an open IP gives access to, and how to protect the admin page |
| [Operations](docs/operations.md) | State file, backup, restore, logs |
| [Troubleshooting](docs/troubleshooting.md) | Common problems and error messages |

## Before you deploy

- All invites share one allowlist, so an open IP can reach every guarded route.
- Mobile carriers often share one IP between several customers (carrier NAT). When that IP is
  open, all of them can reach your guarded routes.
- IPs are matched exactly. If your hostnames have both A and AAAA records, a visitor can open
  their IPv4 address and then be refused because they reach the app over IPv6. Publish only one
  record type for sesame and your apps.
- Your proxy must overwrite the IP header instead of appending to it. To test this, send
  `X-Forwarded-For: <an open IP>` (`X-Real-IP` with nginx) from a closed IP. You should get a
  404.

## Tests

```sh
go test ./...
```

## License

sesame is licensed under the [GNU AGPL, version 3](LICENSE).
