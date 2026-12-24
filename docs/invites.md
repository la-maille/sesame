# Invites

An invite is a link you send to one person. Tapping its button opens their current IP for the
invite's access duration. You manage invites on the admin page.

Create one invite per person. Anyone who has the link can use it.

## Create an invite

| Field | What it sets |
|---|---|
| Name | Who it's for, up to 100 characters. The person sees it when they open the link. |
| Invite expires | When all access through this invite ends. |
| Access duration | How long each tap opens an IP, in hours. `0.5` is 30 minutes. From 1 minute to 366 days. |

Click Create link, then copy the link. It is only shown once, and sesame doesn't store it. If
you lose it, delete the invite and create another one.

The dates use the server's time zone.

## What the visitor sees

The page shows their name, their IP and a button. Only the button opens the IP.

| Page | When |
|---|---|
| Open access | Their IP is closed. |
| Renew access | Their IP is already open. Tapping restarts the access duration. |
| Access open | They tapped the button. The page shows when access ends. |
| "You're on a local network" | They came from a private IP. See [Troubleshooting](troubleshooting.md#youre-on-a-local-network). |
| "sesame can't read your IP address" | Your proxy doesn't send their IP correctly. See [Troubleshooting](troubleshooting.md#sesame-cant-read-your-ip-address). |
| An empty 404 | The link is wrong, expired, revoked or deleted. |

Tell the person to open the link from the connection they will use. Wi-Fi and mobile data have
different IPs. They need the link again when access ends or their IP changes.

## IPs

Each invite keeps the last 3 IPs it opened. Opening another one closes and removes the IP that
was tapped longest ago. The number is set with `--max-ips`.

An open IP closes at the end of the access duration or when the invite expires, whichever comes
first.

Click the arrow next to an invite to see its IPs. Closed IPs stay in the list until newer ones
replace them.

## Edit an invite

Click a name, expiry or duration to change it. The link stays the same.

| Change | Effect |
|---|---|
| Name | Shown on the invite page. |
| Earlier expiry | Also applies to the IPs that are already open. |
| Later expiry | Open IPs keep their end time. The person has to tap again to extend their access. |
| Access duration | Applies from the next tap. |

Setting a future expiry on an expired invite makes its link work again.

## Apply your changes

Edits, revocations and deletions stay pending until you click Apply changes, in the bar at the
bottom of the page. Click the count to review them or undo one. Reset discards them all.

Pending changes are saved together. If one fails, none of them is saved.

With JavaScript off, you can create, revoke and delete invites, but not edit them. Revoking and
deleting then take effect when you confirm. Opening the confirmation dialogs requires a browser
that supports `commandfor`.

## Revoke or delete

Revoke access and Delete invite are in the menu at the end of the invite's row. To revoke one
IP, click the arrow next to the invite, then the button next to the IP.

| Action | Effect |
|---|---|
| Revoke an IP | Closes that IP. The link still works and can open it again. |
| Revoke access | Disables the link and closes all its IPs. The invite stays in the list. |
| Delete invite | Disables the link, closes all its IPs and removes the invite from the list. |

A revoked link can't be restored. Create another invite instead.

If two invites opened the same IP, revoking one leaves the IP open through the other.
