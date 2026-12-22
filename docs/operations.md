# Operations

These commands are for the [systemd service](install.md#systemd) or the
[NixOS module](install.md#nixos).

## The state file

sesame stores its state in one JSON file, `/var/lib/sesame/state.json` unless you changed
`--state`. It creates the file with the first invite, readable only by the user it runs as.

Don't edit the file while sesame is running. It is only read at startup, and the next change
overwrites it.

If the file is corrupt, sesame doesn't start and doesn't modify the file.

## Back up

Copy the file. You don't have to stop sesame:

```sh
sudo cp /var/lib/sesame/state.json "sesame-$(date +%F).json"
```

## Restore

```sh
sudo systemctl stop sesame
sudo cp sesame-2027-01-10.json /var/lib/sesame/state.json
sudo chown --reference=/var/lib/sesame/ /var/lib/sesame/state.json
sudo systemctl start sesame
```

On a new machine, start sesame once first, so systemd creates the directory.

A restore also brings back invites you revoked or deleted after the backup. Check the list, and
revoke them again.

## Logs

```sh
journalctl -u sesame
```

| Line | Meaning |
|---|---|
| `invited friend=1 expires=... window=24h0m0s` | You created an invite. |
| `opened friend=1 ip=203.0.113.7 until=...` | Someone tapped Open access or Renew access. |
| `refused token ip=203.0.113.7` | Someone opened a link that's wrong, expired, revoked or deleted. |
| `edit friend=1` | You changed an invite. |
| `revoke friend=1` | You revoked an invite. |
| `revoked friend=1 ip=203.0.113.7` | You closed one IP. |
| `delete friend=1` | You deleted an invite. |

With JavaScript off, revoking or deleting an invite logs `revoked friend=1` or
`deleted friend=1`.

`friend` is the invite's number. To see which name it belongs to:

```sh
sudo jq -r '.friends[] | "\(.id) \(.name)"' /var/lib/sesame/state.json
```

Checks for guarded routes aren't logged.
