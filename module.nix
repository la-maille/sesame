# sesame as a NixOS service: invite links that open a visitor's IP, for a reverse proxy's
# forward auth. How it behaves and how to wire a proxy to it: README.md and docs/.
# The admin listener has no sign-in: keep it on loopback, behind a private name.
# backup: /var/lib/sesame (state.json: invitations and their open IPs; losing it means
# inviting everyone again)
{ config, lib, pkgs, ... }:
let
  cfg = config.services.sesame;
  inherit (lib) mkOption types;
in
{
  options.services.sesame = {
    enable = lib.mkEnableOption "sesame, invite links that open a visitor's IP";
    package = mkOption {
      type = types.package;
      default = pkgs.callPackage ./package.nix { };
      defaultText = lib.literalExpression "pkgs.callPackage ./package.nix { }";
      description = "The sesame package.";
    };
    publicListen = mkOption {
      type = types.str;
      default = "127.0.0.1:8099";
      description = "Address for the invitation pages and /check.";
    };
    adminListen = mkOption {
      type = types.str;
      default = "127.0.0.1:8100";
      description = "Address for the admin page, which has no sign-in.";
    };
    publicURL = mkOption {
      type = types.str;
      example = "https://sesame.example.org";
      description = "Base of invitation links.";
    };
    adminOrigin = mkOption {
      type = types.str;
      example = "https://sesame.lan";
      description = "The admin page's origin. The page answers 403 at any other address.";
    };
    window = mkOption {
      type = types.str;
      default = "24h";
      description = "Prefilled access duration for new invites, 1m to 8784h (a Go duration).";
    };
    maxIPs = mkOption {
      type = types.ints.positive;
      default = 3;
      description = "IPs kept per invitation.";
    };
    defaultExpiry = mkOption {
      type = types.str;
      default = "720h";
      description = "Prefilled expiry for new invitations (a Go duration).";
    };
    ipHeader = mkOption {
      type = types.str;
      default = "X-Forwarded-For";
      description = "Header the proxy puts the visitor's IP in. The proxy must overwrite it, not append.";
    };
    trustedProxies = mkOption {
      type = types.listOf types.str;
      default = [ "127.0.0.1" "::1" ];
      description = "TCP peers allowed to talk to sesame (IPs or CIDRs). The unit may reach nothing else.";
    };
    allowPrivate = mkOption {
      type = types.bool;
      default = false;
      description = "Also open private, loopback and carrier-NAT addresses.";
    };
    denyStatus = mkOption {
      type = types.ints.between 400 499;
      default = 404;
      description = "What /check answers for a closed IP (403 for nginx's auth_request).";
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [{
      assertion = cfg.trustedProxies != [ ];
      message = "services.sesame.trustedProxies must not be empty: sesame refuses to start without it.";
    }];
    systemd.services.sesame = {
      description = "sesame, invite links that open a visitor's IP";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ];
      serviceConfig = {
        # systemd expands % specifiers inside ExecStart even within shell quotes.
        ExecStart = lib.escapeShellArgs (map (builtins.replaceStrings [ "%" ] [ "%%" ]) ([
          (lib.getExe cfg.package)
          "--state" "/var/lib/sesame/state.json"
          "--public-listen" cfg.publicListen
          "--admin-listen" cfg.adminListen
          "--public-url" cfg.publicURL
          "--admin-origin" cfg.adminOrigin
          "--window" cfg.window
          "--max-ips" (toString cfg.maxIPs)
          "--default-expiry" cfg.defaultExpiry
          "--ip-header" cfg.ipHeader
          "--trusted-proxies" (lib.concatStringsSep "," cfg.trustedProxies)
          "--deny-status" (toString cfg.denyStatus)
        ] ++ lib.optional cfg.allowPrivate "--allow-private"));
        Restart = "always";
        DynamicUser = true;
        StateDirectory = "sesame";
        StateDirectoryMode = "0700";
        UMask = "0077";
        CapabilityBoundingSet = "";
        NoNewPrivileges = true;
        ProtectSystem = "strict";
        ProtectHome = true;
        PrivateTmp = true;
        PrivateDevices = true;
        ProtectKernelTunables = true;
        ProtectKernelModules = true;
        ProtectKernelLogs = true;
        ProtectControlGroups = true;
        ProtectClock = true;
        ProtectHostname = true;
        ProtectProc = "invisible";
        ProcSubset = "pid";
        RestrictNamespaces = true;
        RestrictRealtime = true;
        LockPersonality = true;
        MemoryDenyWriteExecute = true;
        SystemCallArchitectures = "native";
        SystemCallFilter = "@system-service";
        RestrictAddressFamilies = "AF_INET AF_INET6";
        IPAddressAllow = cfg.trustedProxies;
        IPAddressDeny = "any";
      };
    };
  };
}
