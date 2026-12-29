---
sidebar:
  order: 13
---

# The admin section

Accounts with the admin role get an extra section in the sidebar. It's where you manage users and look after the instance. Its backups page and the database role warning it can show have pages of their own: [Backups and restore](backups.md) and [Database role](database-role.md).

## Admin dashboard

A summary view: how many users and admins exist, the total number of games across the instance, and shortcuts to create or manage users.

## User management

Under **User Management** you can:

- **Create users** with a username and password, optionally granting them the admin role.
- **Edit a user** — change their username, toggle the admin role, or activate/deactivate the account. Deactivating blocks sign-in without deleting anything. You can't deactivate or remove your own account this way, so an instance can't lock itself out.
- **Reset a password** for a user who's locked out. It signs the user out everywhere. Their API keys keep working unless you tick **Also revoke all of this user's API keys**: tick it when someone else may have had access to the account, since anyone who got into it could have created a key.
- **Turn off Two-factor sign-in** for a user who can no longer get a code (see below).
- **Delete a user**, which also removes their games and data. Because that's destructive, it tells you how much will be removed and asks you to type the username to confirm.

The admin role is what unlocks this section, backups, the activity feed, maintenance, and the database reset — so grant it sparingly.

### Two-factor sign-in

Users turn on [Two-factor sign-in](../user/getting-started.md#two-factor-sign-in) for themselves; you can't turn it on for them or require it. The user list marks the users who have it on, and a user's page says whether it is on or off.

A user who has lost both their authenticator app and their Recovery codes can't sign in. Open their page and choose **Turn off** under **Two-factor sign-in**, or run `nexctl admin user reset-2fa <id>`. They are signed out everywhere and can then sign in with their password alone, so make sure it is really them asking. Their API keys keep working.

Resetting a password leaves Two-factor sign-in on, so a user who has lost both needs both reset.

You can't do this for your own account, where turning it off takes a code. If you are the only admin and have lost both, run `nexorious reset-2fa <username>` on the server host (see [Command-line tools](command-line.md)).

## Maintenance

The **Maintenance** page runs occasional, instance-wide jobs by hand:

- **Refresh metadata** — re-pull game details from IGDB (titles, cover art, ratings, and so on) so your catalogue reflects IGDB's latest data.
- **Refresh store links** — re-resolve the direct storefront links shown on games.

Each shows progress while running, lets you cancel it, and reports failures with a retry option. Alongside these, Nexorious runs its own periodic housekeeping in the background — pruning old sync history and finished jobs, polling for scheduled backups, and clearing out expired exports — so those tables don't grow without bound. That housekeeping needs no attention from you; some of its retention windows are adjustable through environment variables (for example sync-history and notification-event retention), while others are fixed.

### Price tracking

Users can [track the prices](../user/price-tracking.md) of games on their wishlist. The server asks Steam, GOG, the Microsoft Store, the Nintendo eShop, the PlayStation Store, the Epic Games Store and itch.io for them, and Humble Bundle if you turn it on, by default once a day for each user with something to follow. The requests name Nexorious and its website, except those to the Epic Games Store, which answers only its own launcher: they name that. None names your server or its users.

**Track prices on this server** turns this off for everyone. It disappears from the interface and running price checks and **Track all** are stopped, but what users track is kept, so turning it on again picks up where they left off.

**Ask Humble Bundle for prices** is off until you turn it on, because Humble doesn't seem to like being asked by a program:

- Its `robots.txt` doesn't allow automated reading of the site without permission from its owner.
- It sometimes answers with a bot check. Nexorious doesn't work around that, so looking for a game there can fail.
- It may block your server's IP address, for a while or for good. Library sync with Humble could then stop working too, and so could Humble's site for anyone who shares that address, such as your household if you host at home.

Nexorious keeps the number of requests down, but whether to take that chance is up to you.

Humble also answers with the prices of the country your server's requests come from, so only users with that deal region can follow prices there.

It covers both Humble's downloads and its Steam keys. Turning it off hides them, but what users follow there is kept.

## Activity feed

**Activity** is the instance's event log, newest first. Filter it by category, event type, scope (user-level vs admin-level), the user involved, or a date range, and expand any entry for its full detail. It's the first place to look when you want to know what happened and when.

## Database reset

The Maintenance page also has a **database reset** in its danger zone. It permanently clears the library data — every user's games, pools, tags, sync configurations, and jobs — and removes all non-admin users, returning the instance to a near-empty state. It deliberately keeps admin accounts and your existing backups, so it's a data wipe rather than a full factory reset. It's guarded by a typed confirmation (you type `RESET`). You'll rarely want this outside of testing, and it is not the upgrade mechanism (see below).
