# HassFleet Connector

Connects this Home Assistant to your HassFleet manager, so HassFleet can show
its updates, Repairs and backups and install updates when you ask.

## Setup

1. In HassFleet, click **Add instance** and choose **Home Assistant app**.
2. Copy the connection key it shows.
3. Paste it in the **Configuration** tab of this app, save, and start the app.

HassFleet shows the instance as connected within a few seconds.

## What the connector can do

The connector only answers a fixed set of requests:

- read the Home Assistant version, pending updates, Repairs, backup list,
  devices that do not respond, low batteries, the processor and memory use,
  and the warnings and errors in the system log
- install updates you selected in HassFleet, with a backup first if you chose that
- look for new versions, and skip a version
- restart Home Assistant (also in safe mode) or reboot the machine
- make a backup now
- send a message with a `notify` service
- send a backup to HassFleet, only when you switch on **Allow backup copies**
  in the **Configuration** tab. Encrypted backups stay encrypted with this
  instance's backup key; HassFleet cannot open them.

It cannot control devices, change configuration, call other services or open
a shell. The connection goes out from this instance to HassFleet over TLS, and
the connector checks the manager's certificate against the key you pasted.

## Moving to a new manager or key

Paste a new connection key (HassFleet: instance menu › **New connection key**)
and restart the app.
