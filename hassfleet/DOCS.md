# HassFleet

Runs the HassFleet manager on this Home Assistant. Open the web UI to start
the guided setup.

- **Dashboard:** port 8080.
- **Connector port:** 7443. Other instances on your network reach it
  directly. For instances at other sites, forward TCP 7443 to this machine
  (or use Tailscale). The dashboard port does not need to be exposed.

Data (accounts, instances, the certificate connectors trust) is kept in this
app's data folder and included in Home Assistant backups. You can also
download HassFleet's own backup under Settings › Backups, encrypted with a
password you choose, and restore it on the first screen of a new HassFleet.

People can open the Home Assistant of other instances through HassFleet when
you give it a domain under **Settings › Connectors**, such as
`ha.example.com`. That needs a reverse proxy with a wildcard certificate that
sends `*.ha.example.com` to port 8080. The
[README](https://github.com/BlameTheDNS/HassFleet#open-home-assistant-through-hassfleet)
has the steps.

HassFleet also keeps the history behind **Trends** there: disk use, memory
use and time online per instance, per hour for a month and per day for a
year.

Backup copies of other instances (when you switch them on) are kept in
`backups` in the same folder, so they are also part of this Home Assistant's
own backups. Keep the number of copies low (Settings › Backups) if that
makes its backups too large.
