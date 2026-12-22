# HassFleet

Manage all your Home Assistant instances from one screen: which ones are
online, which updates are waiting, open Repairs, health (disk, memory,
devices that do not respond, low batteries), the log and the last backup,
with buttons to update, restart and back up. HassFleet can keep copies of
backups off the instance. The dashboard follows Home Assistant's own look.

Instances connect **out** to HassFleet, so they need no port forwarding. Only
the manager needs one reachable port.

```
 Home Assistant ── HassFleet Connector ──┐
 Home Assistant ── HassFleet Connector ──┼── outbound TLS ──▶ HassFleet manager ◀── you
 Home Assistant ◀── direct (URL+token) ──┘                    (port 7443)        (port 8080)
```

## Install the manager

Pick one.

**Docker Compose**

```yaml
services:
  hassfleet:
    image: ghcr.io/blamethedns/hassfleet:latest
    restart: unless-stopped
    ports:
      - "8080:8080"   # dashboard (keep on your LAN or behind a reverse proxy)
      - "7443:7443"   # connectors dial in here
    environment:
      - TZ=Europe/Amsterdam   # your time zone, for the days in Trends
    volumes:
      - ./hassfleet:/data
```

**As an app on one main Home Assistant**: add this repository to the app
store (Settings › Apps › App store › ⋮ › Repositories, add
`https://github.com/BlameTheDNS/HassFleet`) and install **HassFleet**.

Open the dashboard and follow the guided setup: create the admin account, set
up two-factor sign-in, set the address connectors use, and add your first
instance.

Creating the account needs the **setup code** that HassFleet prints in its log
at start (the app's **Log** tab, or `docker logs hassfleet`), so nobody else on
the network can claim a fresh install first.

## Add an instance

Click **Add instance**. The guide offers three ways:

| Way | For | Needs |
|---|---|---|
| Home Assistant app | Home Assistant OS, Supervised | The **HassFleet Connector** app and the connection key. No token. |
| Docker container | Home Assistant Container | The connector container, the key and a long-lived token |
| Direct connection | Anything HassFleet can reach | The instance URL (local or Nabu Casa) and a long-lived token |

The guide waits and checks every two seconds until the instance is online.

## People and groups

Admins invite people under **Settings › People** with a one-time link (valid
48 hours).
The invited person picks a username and password and sets up two-factor
sign-in.

Put instances in **groups** (for example *Family* or *Customers*) from the
instance's ⋮ menu, and give each user a level per group or per instance:

| Level | Can |
|---|---|
| View | See status, updates, repairs and activity |
| Update | Also install updates and check now |
| Manage | Also rename, make connection keys, remove, and add instances to the group |

Admins can do everything, including users, groups and settings. Users only see
the instances they have a level for. Someone who lost their password or phone
gets a reset link from an admin.

## Notifications

Under **Settings › Notifications** an admin chooses what to be told about:
an instance offline for a few minutes, an integration that fails to set up,
updates that finished or did not work, new updates, a backup that is too old
or did not work, a disk that is 90% full or a battery at 20% or lower, and
sign-in problems or account changes. Alerts that follow each other
closely are sent as one message.

- **Home Assistant:** through a notify service on one of your instances, for
  example `notify.mobile_app_<phone>` for the Companion app. The connector
  only lists and calls `notify` services; it needs connector 0.5.0 or later.
- **E-mail:** through your own SMTP server, with STARTTLS or TLS. The
  password is stored encrypted.

The **weekly summary** (off by default) tells you once a week, at the day and
time you choose, what needs you: an instance that is offline, a disk that is
or soon gets full, a backup that is missing or damaged. By e-mail you also get
a table with time online, updates, backup and what is worth knowing for every
instance; through Home Assistant only what needs you. **Send now** shows what
it looks like.

## Trends

Every instance page shows disk use, memory use and time online over 7 days, 30
days or a year, and when a disk that keeps filling up reaches 90%. HassFleet
measures this itself from version 0.11.0 on and keeps it in
`/data/history.json`: per hour for a month, per day for a year.

## What works where

| | HA OS / Supervised | Container | Direct |
|---|---|---|---|
| Status, version, Repairs | yes | yes | yes |
| Core, OS and app updates | yes | Core via new image | as the instance |
| HACS and device firmware updates | yes | yes | yes |
| Backups, Back up now, copies | yes | yes (HA 2025.1+) | yes |
| Disk use | yes | – | – |
| Memory and processor use | connector app | – | – |
| Trends: time online | yes | yes | yes |
| Trends: disk and memory | connector app | – | – |
| Devices not responding, low batteries, log | yes | yes | yes |
| Open Home Assistant through HassFleet | yes | yes | – |

## Open Home Assistant through HassFleet

People who may manage an instance can open its Home Assistant from HassFleet,
also when that instance cannot be reached from outside: the pages go over the
connector's connection. They still log in to Home Assistant itself. It works
for instances with a connector (0.12.0 or later) and is off until you do three
things.

1. **Give instances a domain.** Every instance gets its own name, such as
   `julian.ha.example.com`. Make a DNS record for `*.ha.example.com` that
   leads to your reverse proxy, and in the proxy a host `*.ha.example.com`
   to HassFleet's dashboard (port 8080), with a wildcard certificate (that
   needs a DNS challenge). The proxy must pass on the host name,
   `X-Forwarded-Proto` and WebSockets; Zoraxy does. HassFleet itself needs a
   name outside that domain, such as `hassfleet.example.com`. Then fill in
   `ha.example.com` under **Settings › Connectors** and choose **Test**.
2. **Allow it on the instance.** Turn on **Allow opening from HassFleet** in
   the HassFleet Connector app's configuration, or give the Docker connector
   `HASSFLEET_ALLOW_OPENING=true`. HassFleet cannot turn this on itself.
3. **Switch it on** in the card *Open through HassFleet* on the instance's
   page.

An open instance closes when you log out of HassFleet, when you lose the
rights to manage it, after 30 minutes without use and after 12 hours. The
card shows who has it open, and **Close all** disconnects everyone.

Good to know:

- Home Assistant sees everyone come from the connector's address, so from the
  local network. Users who *can only log in from the local network* can log in
  this way too.
- If Home Assistant lets the connector's address in without a password
  (`trusted_networks`), the connector refuses to open it.
- With `ip_ban_enabled`, too many wrong passwords block the connector's
  address, and so the connector itself. Remove it from `ip_bans.yaml` then.

## Backups

**Back up now…** on an instance (or the backup button at the top of Fleet for
several, one at a time) makes a backup like Home Assistant's automatic ones,
with the same locations and encryption key, or of Home Assistant only. It
needs update rights.

HassFleet can also keep **copies** of backups, so they survive when the
instance's disk does not. Switch on *Copy every new backup to HassFleet* in an
instance's Backups card (manage rights). HassFleet then copies each new
backup and keeps the newest 3 (Settings › Backups). Copies are stored in
`/data/backups` of the manager, so give it room. Only people with manage
rights can download them. An encrypted backup stays encrypted: HassFleet
cannot open it, so keep the instance's backup key.

For instances with a connector, the instance's owner must allow it first:
turn on **Allow backup copies** in the HassFleet Connector app's
configuration, or give the Docker connector `HASSFLEET_BACKUP_COPIES=true`.
HassFleet cannot turn this on itself. Removing an instance deletes its
copies.

HassFleet **checks** every copy after it is made and again each week: the file
must be whole and unchanged, and everything the backup lists must be in it. A
damaged copy shows in the Backups card and sends a notification. HassFleet
cannot see inside the encrypted parts, only whether they are there and have
the right length, so trying a restore now and then is still a good idea.

### HassFleet's own backup

**Settings › Backups › HassFleet's own backup** downloads everything a new
HassFleet needs to take over: instances, people, settings, activity, history and keys.
Backup copies are not included. The file is encrypted with a password you
choose; without that password nobody can open it, you neither. Keep both
somewhere else than on the machine HassFleet runs on.

To restore it, switch the old HassFleet off, start a new one and choose
**Restore a backup** on the first screen. Everyone logs in with the account
they had. Connectors come back by themselves when their address (Settings ›
Connectors) leads to the new machine, so a name such as `hassfleet.example.com`
moves more easily than an IP address.

## Security

- The connector answers only a fixed list of requests: read status, install
  the updates you selected, look for new versions (refresh update entities),
  skip an update's current version, restart Home Assistant (also in safe
  mode) or reboot the machine, make a backup, read the log, and send a
  message with a `notify` service. Sending a backup to HassFleet only works
  when the instance's owner allowed it in the connector's own configuration.
  It cannot control devices, change configuration or call other services,
  so even a compromised manager cannot take over an instance.
- Opening Home Assistant through HassFleet is the exception, and works only
  when the instance's owner allowed it in the connector. The connector never
  adds its own login and passes requests on to its own Home Assistant only.
  What people do there does go through HassFleet, their Home Assistant login
  included, so allow it only for a HassFleet you trust.
- Every instance opens on its own address with its own cookie. It cannot see
  HassFleet's cookies, and pages of one instance cannot send requests to
  another.
- Connectors pin the manager's self-signed certificate (its fingerprint is
  part of the connection key). A connection key works once and expires after
  7 days; the connector then uses its own token, which you can revoke by
  removing the instance.
- Direct-mode tokens are stored encrypted.
- Put the dashboard behind HTTPS (for example Zoraxy) if you open it from
  outside your home. The dashboard port does not need to be exposed for
  connectors.

Signing in:

- Two-factor sign-in with an authenticator app is required for every account.
  You get 10 single-use recovery codes; keep them in your password manager.
- Passkeys (fingerprint, face, device PIN or a security key) can replace
  password and code. Browsers only allow passkeys over HTTPS, so add them when
  you open HassFleet through its HTTPS address, for example via a reverse proxy.
- Sessions end after 30 minutes without activity and after 12 hours at most.
  Repeated failed sign-ins are slowed down per address and per account.
- Changing the password, recovery codes, authenticator or passkeys, and
  downloading HassFleet's own backup, asks for the password and a code again.
- Activity shows who did what, and from which address.

## Development

```sh
go test ./...
HASSFLEET_DATA=./data go run ./cmd/manager
HASSFLEET_DATA=./data/c HASSFLEET_KEY=hfk1_... HA_URL=http://ha:8123 HA_TOKEN=... go run ./cmd/connector
```

The tunnel design (connectors dialling out over TLS, one multiplexed link,
one-time enrollment) follows [Zoraxy-Relay](https://github.com/BlameTheDNS/Zoraxy-Relay).

Not affiliated with Home Assistant or Nabu Casa.

## License

MIT

## AI Usage

AI is used in order to create this project
