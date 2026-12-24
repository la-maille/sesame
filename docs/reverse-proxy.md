# Reverse proxy

For each request to a guarded route, your proxy sends a request to sesame, which checks whether
the visitor's IP is open. The proxy also serves the invite pages.

## What your proxy has to do

Any proxy that supports forward authentication works. It has to:

- Send a GET to `/check` for each request to a guarded route. Let the request through on a 200
  and refuse it on anything else.
- Put the visitor's IP in one header, on `/check` and on `/i/*`. The default is
  `X-Forwarded-For`, and you can change it with `--ip-header`.
- Overwrite that header. It must not append to it or pass on what the visitor sent.
- Expose only `/i/*` from the public listener.
- Exclude `/i/*` from its access log. The URL contains the token.

## Caddy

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

Caddy overwrites `X-Forwarded-For` by default, unless `trusted_proxies` is set. In that case,
see [Behind a CDN or another proxy](#behind-a-cdn-or-another-proxy).

If sesame is down, Caddy answers 502 on guarded routes. To answer 404 instead, add this to the
site:

```caddyfile
handle_errors 502 503 504 {
	respond 404
}
```

This also applies when the app itself is down.

## nginx

Run sesame with `--deny-status 403 --ip-header X-Real-IP`. nginx only accepts 401 and 403 as a
refusal, and turns any other status into a 500.

In your app's server block:

```nginx
location / {
    auth_request /sesame-check;
    error_page 403 =404 /sesame-empty;
    proxy_pass http://127.0.0.1:8080;
}
location = /sesame-check {
    internal;
    proxy_pass http://127.0.0.1:8099/check;
    proxy_pass_request_body off;
    proxy_set_header Content-Length "";
    proxy_set_header X-Real-IP $remote_addr;
}
location = /sesame-empty {
    internal;
    default_type text/plain;
    return 404 "";
}
```

In the server block for `sesame.example.org`:

```nginx
location /i/ {
    access_log off; # the path holds the token
    proxy_pass http://127.0.0.1:8099;
    proxy_set_header X-Real-IP $remote_addr;
}
location / {
    return 404;
}
```

Keep the `X-Real-IP` line in both places. Without it, nginx forwards the `X-Real-IP` header sent
by the visitor, who can then open any IP.

## Traefik

In a dynamic configuration file:

```yaml
http:
  middlewares:
    sesame:
      forwardAuth:
        address: http://127.0.0.1:8099/check
        trustForwardHeader: false

  routers:
    files:
      rule: Host(`files.example.org`)
      middlewares: [sesame]
      service: files
    sesame:
      rule: Host(`sesame.example.org`) && PathPrefix(`/i/`)
      service: sesame
      observability:
        accessLogs: false # the path holds the token

  services:
    files:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:8080
    sesame:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:8099
```

Add your entry points and TLS settings to the routers. Leave the entry point's
`forwardedHeaders.trustedIPs` and `forwardedHeaders.insecure` unset, so Traefik drops any
`X-Forwarded-For` a visitor sends.

If Traefik runs in a container, `127.0.0.1` is the container itself. See
[Proxy on another machine or in a container](#proxy-on-another-machine-or-in-a-container).

## Guard only part of an app

To keep share links working, guard only the sign-in page:

```caddyfile
files.example.org {
	handle /login* {
		import sesame
		reverse_proxy 127.0.0.1:8080
	}
	handle {
		reverse_proxy 127.0.0.1:8080
	}
}
```

Paths outside `/login*` stay public, including any API that accepts a password. People who are
signed in stay signed in after their IP closes.

## Let your own network in

sesame ignores private IPs, so devices on your LAN also get a 404. To give them access, skip the
check for them in the proxy.

With Caddy, replace the `(sesame)` snippet:

```caddyfile
(sesame) {
	@outside not remote_ip private_ranges
	forward_auth @outside 127.0.0.1:8099 {
		uri /check
	}
}
```

With nginx, add this to the guarded location, with your own range:

```nginx
satisfy any;
allow 192.168.1.0/24;
deny all;
```

This only works if the proxy sees your devices' LAN addresses. If your devices reach the server
through your public IP, create an invite for them instead.

## Behind a CDN or another proxy

Behind a CDN, your proxy sees the CDN's IP on every connection. A tap would open that IP for
every visitor who comes through the CDN. Take the visitor's IP from the header the CDN sends,
and only trust that header when it comes from the CDN.

With Caddy, run sesame with `--ip-header X-Real-IP`, and list the CDN's addresses in
`trusted_proxies`:

```caddyfile
{
	servers {
		trusted_proxies static 192.0.2.0/24
		trusted_proxies_strict
	}
}

(sesame) {
	forward_auth 127.0.0.1:8099 {
		uri /check
		header_up X-Real-IP {client_ip}
	}
}

files.example.org {
	import sesame
	reverse_proxy 127.0.0.1:8080
}

sesame.example.org {
	handle /i/* {
		log_skip # the path holds the token
		reverse_proxy 127.0.0.1:8099 {
			header_up X-Real-IP {client_ip}
		}
	}
	handle {
		respond 404
	}
}
```

Keep `trusted_proxies_strict`. Without it, Caddy takes the first IP in `X-Forwarded-For`, which
the visitor can set.

## Proxy on another machine or in a container

By default, sesame listens on loopback and only accepts connections from loopback. Change both
settings:

```sh
sesame --public-listen 10.0.0.5:8099 \
  --trusted-proxies 127.0.0.1,::1,10.0.0.2 \
  --public-url https://sesame.example.org \
  --admin-origin https://sesame.lan
```

`10.0.0.5` is sesame's machine and `10.0.0.2` is the proxy. For a proxy in a container, use the
container network's range, such as `172.18.0.0/16`.

Only list the proxy. See [Trusted proxies](configuration.md#trusted-proxies).

## Test it

Run this test after setup, and again when you change the proxy's configuration.

1. On your phone, on mobile data, open an invite and tap Open access. Note the IP on the page.
   It has to be your phone's public IP, not your proxy's or your CDN's.
2. From a machine whose IP is closed and that isn't on your network, request a guarded route:

   ```sh
   curl -i https://files.example.org/
   ```

   You should get a 404.
3. Send the request again, with your phone's IP in the header:

   ```sh
   curl -i -H 'X-Forwarded-For: 203.0.113.7' -H 'X-Real-IP: 203.0.113.7' https://files.example.org/
   ```

   You should still get a 404. If the app answers, your proxy trusts headers from visitors, and
   anyone who knows an open IP can reach the app.

## Endpoints

| Listener | Request | Answer |
|---|---|---|
| public | `GET /check` | 200 if the IP is open. Otherwise `--deny-status` (404). Always empty. |
| public | `GET /i/<token>` | The invite page. Doesn't open an IP. |
| public | `POST /i/<token>` | Opens the visitor's IP. Sent by the button on the invite page. |
| admin | `/` | The admin page. |

An unknown, expired or revoked token gets an empty 404, like any other path. A connection from
outside `--trusted-proxies` gets an empty 403 on both listeners. The admin listener also answers
403 to any host other than the one in `--admin-origin`.
