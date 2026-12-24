# Getting started

Set up sesame with Caddy and create a first invite. For nginx and Traefik, see
[Reverse proxy](reverse-proxy.md).

You need:

- A server that runs Caddy, with an app behind it. The examples use `files.example.org`, on port
  `8080`.
- A second hostname for sesame, `sesame.example.org`, pointing at the same server.
- Go 1.27 or newer.
- A phone on mobile data, to test from outside your network.

## 1. Start sesame

On the server:

```sh
git clone https://github.com/la-maille/sesame.git
cd sesame
go build -o sesame .
./sesame --state ./state.json \
  --public-url https://sesame.example.org \
  --admin-origin http://localhost:8100
```

It prints:

```text
sesame: invite pages on 127.0.0.1:8099, admin on 127.0.0.1:8100
```

## 2. Guard the app

Add the `(sesame)` block to your Caddyfile, import it in your app's site, and add a site for the
invite pages:

```caddyfile
(sesame) {
	forward_auth 127.0.0.1:8099 {
		uri /check
	}
}

files.example.org {
	import sesame
	reverse_proxy 127.0.0.1:8080
}

sesame.example.org {
	handle /i/* {
		log_skip # the path holds the token
		reverse_proxy 127.0.0.1:8099
	}
	handle {
		respond 404
	}
}
```

`(sesame)` is a Caddy snippet. Add `import sesame` to each site you want to guard.

Reload Caddy and open `https://files.example.org`. You should get an empty 404. Devices on your
own network get it too. To give them access, see
[Let your own network in](reverse-proxy.md#let-your-own-network-in).

## 3. Open the admin page

The admin page has no login, and here it only listens on the server's loopback address. Open an
SSH tunnel from your computer:

```sh
ssh -L 8100:127.0.0.1:8100 you@server
```

Then open `http://localhost:8100`. Any other address, including `http://127.0.0.1:8100`,
returns a 403.

To open the page from your LAN or VPN without a tunnel, see
[Protect the admin page](security.md#protect-the-admin-page).

## 4. Create an invite

Enter a name and click Create link. By default, the invite expires in 30 days and each tap gives
24 hours of access.

Copy the link before you leave the page. It isn't shown again.

## 5. Test it

1. On your phone, turn Wi-Fi off and open `https://files.example.org`. You should get the empty
   404.
2. Open the invite link and tap Open access. The page says "Access open" and shows your phone's
   public IP.
3. Open `https://files.example.org` again. The app should load.

If it doesn't, see [Troubleshooting](troubleshooting.md).

## Next

- [Install](install.md) sesame as a service. The service uses another state file, so create your
  invites again there.
- [Test your proxy](reverse-proxy.md#test-it) with forged IP headers.
- Read [Security](security.md) before you send links to other people.
