# Changelog

## 0.12.0

- Open Home Assistant through HassFleet: people with manage rights open an instance's own web interface over the connector's connection, also when the instance cannot be reached from outside. They still log in to Home Assistant itself. For instances with a connector; off by default.
- Every instance opens at its own name below a domain you set under Settings › Connectors (`julian.ha.example.com`). It needs a wildcard DNS record and a reverse proxy with a wildcard certificate that sends `*.ha.example.com` to the dashboard; Test shows whether it leads to HassFleet. The README has the steps.
- The instance's owner has to allow it: new connector option Allow opening from HassFleet (`allow_opening`, or `HASSFLEET_ALLOW_OPENING=true` for Docker). The manager cannot switch it on.
- New card on the instance page: the switch, the address, who has it open now, Open and Close all. Also Open through HassFleet in the ⋮ menu, and the Open Home Assistant button uses it when HassFleet knows no address of the instance.
- An open instance closes right away, running websockets included, on Close all, on logging out of HassFleet, on a password change, and when someone loses the manage right or the switch goes off. It also ends after 30 minutes without use and after 12 hours.
- The connector refuses to open a Home Assistant that lets its address log in without a password (`trusted_networks`), and removes headers that say where the browser is. HassFleet keeps its own cookies away from instances, and refuses requests that a page of one instance sends to another.
- Opening, closing and switching it on or off are in the activity log, with the person and address.
- Fix: a wrong password or code when you changed someone's role or invited an admin still answered 401, which made the page show the login screen. It is 403 now, like the others since 0.10.0.
- New connector request `open`. Needs connector 0.12.0; connectors on 0.9.0 and later keep working for everything else.

## 0.11.0

- Trends: a new card on the instance page with disk use, memory use and time online over 7 days, 30 days or a year. Move over a chart (or use the arrow keys) for the values, or show them as a table. Disk and memory need Home Assistant OS or Supervised; time online works everywhere. New `GET /api/instances/{id}/history?range=7d|30d|1y` (view rights).
- Forecast: when the disk clearly filled up over the last two weeks, the card says when it reaches 90%, or when it is full once it is past that. It uses the median of the slopes between the days, so one large backup or clean-up does not decide it, and says nothing for a disk that goes up and down.
- HassFleet keeps the history itself, in `/data/history.json`: per hour for a month and per day for a year, about 70 kB per instance. It is written every 15 minutes and when HassFleet stops. Time that HassFleet itself was off counts as not measured, not as offline. Removing an instance deletes its history; HassFleet's own backup includes it.
- Weekly summary (Settings › Notifications, admins; off by default): on the day and time you choose. By e-mail a table with time online, updates, backup and what is worth knowing per instance, with what needs attention on top: offline, a disk that is or soon gets full, no recent backup, a damaged backup copy. Through Home Assistant only what needs attention. "Send now" sends it right away. When HassFleet was off at that time it is sent up to 12 hours late.
- E-mails can have an HTML part next to plain text, and are sent as quoted-printable.
- HassFleet saves its history when the container or app is stopped.
- No changes to the connector; connectors on 0.9.x and 0.10.0 keep working.

## 0.10.0

- Backup copies are checked. A new copy is read from start to end: the archive must be whole, `backup.json` readable, and everything it lists (Home Assistant, apps, folders) present. Parts that are not encrypted are unpacked in memory to check their checksum; for encrypted parts the length is compared with the one in their SecureTar header, since HassFleet does not have the backup key.
- The SHA-256 of each copy is stored next to it. HassFleet reads every copy again each week and reports one that changed or cannot be read. Copies made by 0.9.x get their first check after the update.
- The Backups card shows "Complete, checked today" or "Damaged: …" per copy. A damaged copy is a backup notification, once. Damaged copies do not count for the number to keep, so they never push out one that still works.
- HassFleet's own backup (Settings › Backups, admins): one file with the instances, people, settings, activity, the key of the stored tokens and the certificate connectors trust. It is encrypted with a password of your choice (Argon2id, AES-256-GCM). Downloading asks for your own password and a code, and is a security notification. Backup copies are not in it.
- Restore a backup on the first setup screen of a new HassFleet, with the setup code from its log. Connectors reconnect by themselves when the address leads to the new machine. A backup of a newer version is refused.
- Fix: a wrong password or code when confirming a sensitive change answered 401, which made the page show the login screen. It is 403 now.
- Fix: after newer backups were deleted on an instance, HassFleet could copy an older one, remove it right away because newer copies are kept, and start again at every check.
- No changes to the connector; connectors on 0.9.x keep working.

## 0.9.1

- HassFleet moved to `https://github.com/BlameTheDNS/HassFleet`. GitHub forwards the old address, so app store repositories added with it keep working; you can replace it with the new one at any time.
- Images are now published as `ghcr.io/blamethedns/hassfleet` and `ghcr.io/blamethedns/hassfleet-connector`. The apps switch by themselves on update. Docker Compose users change the `image:` line; the old `ghcr.io/miranoverhoef/...` images stay at 0.9.0.
- Go module path is now `github.com/BlameTheDNS/HassFleet`.
- No other changes; connectors on 0.9.0 keep working with manager 0.9.1.

## 0.9.0

- Health: a new card on the instance page with disk use (HA OS and Supervised), memory and processor use of Home Assistant (connector app, from the Supervisor's `/core/stats`), devices whose entities are all unavailable (with integration and since when), and batteries at 20% or lower (one per device). Fleet gets a Health column and the instance page a Health fact.
- New notification kind "A disk fills up or a battery runs low" (on by default): at 90% disk, when there is room again, and when a battery drops to 20% or lower.
- Log: a card with the number of errors and warnings in Home Assistant's system log since it started and the three most recent; Show all opens every entry with source and traceback, and Copy. New `GET /api/instances/{id}/logs` (view rights).
- Back up now…: like the automatic backups (`backup/generate_with_automatic_settings`) or Home Assistant only, per instance or for several one at a time from the backup button at the top of Fleet (update rights). HassFleet waits until it is done and records the result, with the reason when Home Assistant reports a failure.
- Backup copies in HassFleet: per instance switch (manage rights) to copy every new backup to the manager's `/data/backups`, keep the newest N (Settings › Backups, default 3), download (manage rights, in the activity log). A failed copy is a backup notification and is retried after 6 hours. Removing an instance deletes its copies.
- The connector sends a backup only when its owner turned on the new option Allow backup copies (`backup_copies`, or `HASSFLEET_BACKUP_COPIES=true` for Docker). The manager cannot switch it on.
- The connector app's `hassio_role` is now `homeassistant`, which adds read access to `/core/stats` for memory and processor use.
- New connector requests `logs`, `backup` and `backup_download`. Needs connector 0.9.0.
- Fix: the values in the top card of an instance had the small grey style of their labels.
- The dashboard's files are checked again on every use, so a new version shows without clearing the browser's cache.

## 0.8.0

- Restart: ⋮ › Restart… and Restart… on the instance page open a window with Restart Home Assistant, Restart in safe mode and Reboot the machine (only on Home Assistant OS and Supervised), followed by a confirmation. Needs update rights.
- Home Assistant's `homeassistant.restart` checks the configuration itself and refuses when it is not valid; before `hassio.host_reboot` HassFleet runs the configuration check (`/api/config/core/check_config`) and refuses too. The reason is shown.
- While an instance restarts it shows Restarting (with a bar on its page), offline notifications wait, and HassFleet checks every few seconds until Home Assistant answers again. Activity records "back after N seconds", or an error (with an offline notification) when it is not back within 5 minutes (10 for a reboot).
- Restart several instances: the restart button at the top of Fleet, pick the kind and the instances. They restart one at a time; the next starts when the one before is back, and a failure stops the rest.
- New connector request `restart` (core, safe_mode or host). Needs connector 0.8.0.

## 0.7.3

- Check now refreshes the update entities only. On HA OS and Supervised, Home Assistant then reloads the app store itself (the hassio app coordinator does so on every non-scheduled refresh). The WebSocket `supervisor/api` `/store/reload` call is gone: since August 2026 the Supervisor refuses `supervisor/` and `hassio/` commands that an app sends through its Home Assistant proxy, which is where `unauthorized` came from on connector-app instances. It was never about administrator rights.
- No more "the app store was not reloaded" note; from connectors 0.7.1 and 0.7.2 that answer counts as a completed check. Connectors 0.6.0 to 0.7.0 stop before refreshing and get a note to update.
- Connection shows the Home Assistant user HassFleet acts as (`auth/current_user`; "Supervisor" for the connector app) and whether it is an administrator, with how to fix it. An administrator is needed for repairs and the system log, not for looking for updates.
- Needs connector 0.7.3.

## 0.7.2

- The status says whether the token's user is a Home Assistant administrator (WS `auth/current_user`). When not, Connection shows Token: Not an administrator, with how to fix it (Replace token for direct instances, `HA_TOKEN` for Docker connectors). App connectors use the Supervisor's token, which is an administrator's.
- Adding a direct instance refuses a token of a user who is not an administrator.
- New: replace the token of a direct instance (⋮ › Access token, `PUT /api/instances/{id}/token`, manage rights). The new token is tested and must belong to an administrator; the change is in the activity log.
- Needs connector 0.7.2 for the token check on connector instances.

## 0.7.1

- Check now: when Home Assistant refuses the app store reload because the token's user is not an administrator (`unauthorized`), the connector still refreshes every update entity instead of stopping there, and HassFleet says the app store was not reloaded and why. Refreshing the update entities makes Home Assistant ask the Supervisor for new versions, so a new Home Assistant version still shows up.
- "Check all instances now" names the instances that had a problem, grouped by reason, instead of pointing to details that were not there.
- Fix: the connector's "operation not allowed" reached the screen as is; the messages that say which connector version is needed (check, skip, notifications) show again.
- Needs connector 0.7.1 for the first point.

## 0.7.0

- Repairs and failed integrations open a details window: the repair's description (or why setup failed), the last five warnings and errors from Home Assistant's system log for that integration (with count, source and traceback), and buttons to copy everything, open the logs filtered on the integration, and open the integration page or Repairs in Home Assistant.
- Updates Home Assistant cannot install (for example Synology packages) get their own block "Install on the device itself", with a link to the device's own page (its configuration URL) and Skip, which calls `update.skip`.
- The ⋮ menu always offers Open Home Assistant and lists Repairs. The address comes from, in order: an address you set (new menu item Home Assistant address), the external URL, Home Assistant Cloud remote access, the internal URL, the direct URL, or the local network address from the Supervisor.
- The menu stays inside the window when the table is wider than the screen.
- New connector request `skip` (update entities only). Log lines, device links and addresses need connector 0.7.0.

## 0.6.0

- "Check now" and "Check all instances now" ask Home Assistant to look for new versions: on HA OS and Supervised the app store is reloaded, then every update entity is refreshed. Before, a new app version (such as a new connector) only showed up after the Supervisor's own check, which can take hours.
- When an instance runs an older connector than the manager and Home Assistant does not offer the new one yet, HassFleet reloads that instance's app store by itself, at most every 6 hours.
- Updates that cannot be installed from Home Assistant (for example packages on a NAS) are no longer shown as selected, and say to install them on the device itself.
- Needs connector 0.6.0. To get there from an older connector, use Check for updates in Home Assistant's app store once.

## 0.5.0

- Notifications under Settings › Notifications: an instance offline for a set number of minutes (and back), an integration that fails to set up (and works again), updates done or not done, new updates, a backup that is too old, and sign-in problems or account changes. Alerts within 20 seconds of each other are bundled into one message.
- Send through Home Assistant's notify service on an instance of your choice (for example the Companion app on your phone), or by e-mail through your own SMTP server. Each channel has a test button and shows when it last sent or why it failed.
- The connector can list `notify` services and send a message with one, and nothing else; this needs connector 0.5.0 on the instance that sends.

## 0.4.0

- Integrations that failed to set up (for example a cloud integration that cannot reach its service) show under Repairs, count in the Repairs badge, and are logged in Activity when they break and when they work again. Needs connector 0.4.0.
- An update no longer stays on Updating after it is done: HassFleet watches the update entities and finishes as soon as nothing is in progress, logging what was and was not updated.
- The connector installs its own update after the other selected updates, so restarting itself does not cut them off.
- Settings is a list like in Home Assistant: People, Connectors, Appearance, Security and About. Users are now called People and moved from the sidebar to Settings.
- What's new appears once after an update; Settings › About shows the version and the notes of every version.
- App logos are 250×100, the size Home Assistant expects.

## 0.3.0

- Multiple users: admins invite people with a one-time link (48 hours). The invited person chooses a username and password and sets up two-factor sign-in.
- Instance groups: put instances in a group such as *Family* or *Customers* from the ⋮ menu. The Fleet page lists instances per group.
- Rights per group or per instance: View, Update (install updates, check now) or Manage (also rename, connection keys, remove, add instances to the group). Admins can do everything.
- Users only see the instances they have rights for, and only the activity of those instances and their own.
- Reset sign-in: an admin makes a link with which a user who lost their password or phone sets a new password and authenticator.
- Inviting or promoting an admin, and making a reset link, ask for the admin's password and a code again. HassFleet always keeps at least one admin.
- Users & groups page shows each user's rights, two-factor status, passkeys and last login.

## 0.2.0

- Two-factor sign-in is required: set up an authenticator app during first-run setup, or at the first login after upgrading. Comes with 10 single-use recovery codes.
- Passkeys: sign in with fingerprint, face, device PIN or a security key, added under Settings › Security. Needs HTTPS.
- First-run setup asks for the setup code printed in the HassFleet log, so nobody else can claim a new install.
- Settings › Security: new recovery codes, replace the authenticator, manage passkeys, log out other sessions. These, and changing the password, ask for the password and a code again.
- Sessions end after 30 minutes idle or 12 hours, and use a `__Host-` cookie over HTTPS. Failed sign-ins are rate limited.
- Activity records who did what and from which address, including sign-ins, failed attempts and logouts.
- Stricter security headers (Content-Security-Policy, HSTS over HTTPS and more).

## 0.1.2

- Instance page: double-click an instance (or choose Details in its menu) for version, updates, Repairs, system details, connection details and recent activity.
- Open Home Assistant from the instance menu and the instance page, using the instance's external or internal URL.
- Light, dark or follow-system theme, switched from the top bar or under Settings › Appearance.
- The instance menu opens next to its button instead of in the top-left corner.
- App store icon and logo for both apps.
- Connector: also reports the external and internal URL, time zone, number of integrations and entities, OS and Supervisor version, host name and disk usage. Update the connector on each instance to see these.

## 0.1.1

- The connect step of the Add instance wizard now shows the address connectors dial, with a Change button that saves a new address and issues a fresh key.
- The connector address accepts a domain or IP without a port (the control port is added) and strips a pasted URL; a warning appears for localhost.
- Copy buttons work when the dashboard is opened over plain HTTP.

## 0.1.0

First version.

- Fleet dashboard in Home Assistant style: status, version, updates, Repairs and last backup per instance.
- Install selected updates per instance, with a backup first where Home Assistant supports it.
- Guided first-run setup and a guided Add instance wizard that waits until the instance is online.
- Three ways to connect an instance: Home Assistant app (no token), Docker connector, or direct URL + token.
- Connectors dial out to the manager over TLS with a pinned certificate; only a fixed list of operations is allowed.
- Activity log, settings, password change.
