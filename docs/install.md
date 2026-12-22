# Install

[Download](#download) or [build](#build) the binary, then run it as a service with
[systemd](#systemd). You can also use the [container image](#docker), or the
[module](#nixos) on NixOS.

## Download

Each [release](https://github.com/la-maille/sesame/releases) has Linux binaries for `amd64`,
`arm64` and `armv7`:

```sh
curl -LO https://github.com/la-maille/sesame/releases/latest/download/sesame_linux_amd64.tar.gz
curl -LO https://github.com/la-maille/sesame/releases/latest/download/checksums.txt
sha256sum --check --ignore-missing checksums.txt
tar xzf sesame_linux_amd64.tar.gz --strip-components=1
```

The third command should print `sesame_linux_amd64.tar.gz: OK`.

## Build

Building needs Go 1.27 or newer.

```sh
go install github.com/la-maille/sesame@latest
```

This puts `sesame` in `$(go env GOPATH)/bin`. To build it from a checkout instead:

```sh
git clone https://github.com/la-maille/sesame.git
cd sesame
go build -o sesame .
```

The binary is the only file to install.

## systemd

1. Install the binary:

   ```sh
   sudo install -m 755 sesame /usr/local/bin/sesame
   ```

2. Put your settings in `/etc/sesame.env`:

   ```sh
   SESAME_PUBLIC_URL=https://sesame.example.org
   SESAME_ADMIN_ORIGIN=https://sesame.lan
   TZ=Europe/Paris
   ```

   `TZ` is the time zone for expiry times. The default is the server's. For the other variables,
   see [Configuration](configuration.md).

3. Create `/etc/systemd/system/sesame.service`:

   ```ini
   [Unit]
   Description=sesame
   After=network.target

   [Service]
   ExecStart=/usr/local/bin/sesame
   EnvironmentFile=/etc/sesame.env
   DynamicUser=yes
   StateDirectory=sesame
   StateDirectoryMode=0700
   UMask=0077
   Restart=always

   CapabilityBoundingSet=
   NoNewPrivileges=yes
   ProtectSystem=strict
   ProtectHome=yes
   PrivateTmp=yes
   PrivateDevices=yes
   ProtectKernelTunables=yes
   ProtectKernelModules=yes
   ProtectKernelLogs=yes
   ProtectControlGroups=yes
   ProtectClock=yes
   ProtectHostname=yes
   ProtectProc=invisible
   ProcSubset=pid
   RestrictNamespaces=yes
   RestrictRealtime=yes
   LockPersonality=yes
   MemoryDenyWriteExecute=yes
   SystemCallArchitectures=native
   SystemCallFilter=@system-service
   RestrictAddressFamilies=AF_INET AF_INET6

   [Install]
   WantedBy=multi-user.target
   ```

   `StateDirectory` creates `/var/lib/sesame`, where sesame keeps its state by default. The
   lines after `Restart` limit what sesame can do on the server.

4. Start it:

   ```sh
   sudo systemctl daemon-reload
   sudo systemctl enable --now sesame
   ```

5. Check that it answers:

   ```sh
   curl -i http://127.0.0.1:8099/check
   ```

   You should get a 404, or a 403 if you set `SESAME_DENY_STATUS=403`.

Next, [set up your reverse proxy](reverse-proxy.md).

### Update

Download or build the new version, install it over the old one and restart:

```sh
sudo install -m 755 sesame /usr/local/bin/sesame
sudo systemctl restart sesame
```

Invites and open IPs are kept.

## Docker

The image is `ghcr.io/la-maille/sesame`, for `amd64`, `arm64` and `armv7`. It runs as user
`65532` and keeps its state in `/var/lib/sesame`.

If your proxy runs on the host, use the host's network, so sesame and the proxy reach each other
on `127.0.0.1`. In `compose.yaml`:

```yaml
services:
  sesame:
    image: ghcr.io/la-maille/sesame:latest
    network_mode: host
    restart: unless-stopped
    environment:
      SESAME_PUBLIC_URL: https://sesame.example.org
      SESAME_ADMIN_ORIGIN: https://sesame.lan
      TZ: Europe/Paris
    volumes:
      - sesame:/var/lib/sesame

volumes:
  sesame:
```

If your proxy runs in a container, put sesame on the proxy's network instead. Replace
`network_mode` with that network, and add these variables:

```yaml
      SESAME_PUBLIC_LISTEN: ":8099"
      SESAME_ADMIN_LISTEN: ":8100"
      SESAME_TRUSTED_PROXIES: 172.18.0.0/16
```

Use your network's own range. `docker network inspect` shows it. The proxy then reaches sesame
at `sesame:8099` and `sesame:8100`. Every container on that network can connect to the admin
page, so only put containers you trust on it. Don't publish the ports.

The time zone is UTC unless you set `TZ`.

Start it, then check that it's running:

```sh
docker compose up -d
docker compose logs sesame
```

You should see `sesame: invite pages on`, followed by the two addresses.

To update:

```sh
docker compose pull
docker compose up -d
```

## NixOS

The flake's `nixosModules.default` runs sesame as a systemd service with `DynamicUser`:

```nix
{
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
  inputs.sesame.url = "github:la-maille/sesame";
  inputs.sesame.inputs.nixpkgs.follows = "nixpkgs";

  outputs = { nixpkgs, sesame, ... }: {
    nixosConfigurations.myhost = nixpkgs.lib.nixosSystem {
      modules = [
        ./configuration.nix
        sesame.nixosModules.default
        {
          services.sesame = {
            enable = true;
            publicURL = "https://sesame.example.org";
            adminOrigin = "https://sesame.lan";
          };
        }
      ];
    };
  };
}
```

Without flakes, import `module.nix` from a checkout and set the same options:

```nix
{
  imports = [ /path/to/sesame/module.nix ];
  services.sesame = {
    enable = true;
    publicURL = "https://sesame.example.org";
    adminOrigin = "https://sesame.lan";
  };
}
```

### Options

`enable`, `publicURL` and `adminOrigin` are required. The other options match the flags in
[Configuration](configuration.md) and have the same defaults:

| Option | Flag | Type |
|---|---|---|
| `publicURL` | `--public-url` | string |
| `adminOrigin` | `--admin-origin` | string |
| `publicListen` | `--public-listen` | string |
| `adminListen` | `--admin-listen` | string |
| `window` | `--window` | string, a Go duration |
| `maxIPs` | `--max-ips` | integer |
| `defaultExpiry` | `--default-expiry` | string, a Go duration |
| `ipHeader` | `--ip-header` | string |
| `trustedProxies` | `--trusted-proxies` | list of strings |
| `allowPrivate` | `--allow-private` | boolean |
| `denyStatus` | `--deny-status` | integer |
| `package` | | The sesame package to run |

There is no option for `--state`. The state file is `/var/lib/sesame/state.json`.

### Go version

The module builds sesame with your nixpkgs' Go, and stops with an error if it's older than the
version in `go.mod`. To use the flake's own build instead:

```nix
services.sesame.package = sesame.packages.${system}.default;
```

`nix build` builds the package and runs the tests.

### Access from other machines

The unit only accepts traffic from the addresses in `trustedProxies`. Connections from other
addresses time out. If your proxy runs on another machine:

- Set `publicListen` to an address the proxy can reach.
- Add the proxy's address to `trustedProxies`. This replaces the default list, so keep
  `127.0.0.1` and `::1` if you still need them.
- Open the port in `networking.firewall`.
