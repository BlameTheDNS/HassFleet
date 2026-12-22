// What's new, per version, newest first. Every release adds an entry here;
// a test checks that the current version has one.
const RELEASES = [
  {
    version: "0.12.0",
    notes: [
      "Open Home Assistant through HassFleet: open an instance right from here, also when you cannot reach it from outside. It goes over the connector, and you still log in to Home Assistant itself. You see who has it open, and Close all disconnects everyone.",
      "It is off until you set it up: give instances a domain under Settings › Connectors (your reverse proxy needs a wildcard certificate for it), turn on Allow opening from HassFleet in the connector's configuration, and switch it on on the instance's page. The README has the steps.",
      "Fixed: a wrong password when you changed someone's role or invited an admin sent you to the login screen while you were still logged in.",
      "Update the connectors to 0.12.0 to open instances. Everything else keeps working with older ones.",
    ],
  },
  {
    version: "0.11.0",
    notes: [
      "Trends on every instance: disk, memory and how long it was online, over 7 days, 30 days or a year. When a disk keeps filling up you see when it gets to 90%. HassFleet starts measuring with this version, so the lines grow from today.",
      "Weekly summary: once a week an e-mail with what needs you and one line per instance (online, updates, backup and what is worth knowing). Through Home Assistant you get a short version. Switch it on under Settings › Notifications; Send now shows you what it looks like.",
      "The history is in HassFleet's own backup too.",
      "Connectors do not need this update.",
    ],
  },
  {
    version: "0.10.0",
    notes: [
      "HassFleet checks the backup copies it keeps: every new copy is read from start to end, and again every week. The Backups card shows Complete, or what is wrong, such as an app that is missing from it. A damaged copy sends a backup notification and never pushes out one that still works.",
      "HassFleet's own backup: download everything HassFleet knows (instances, people, settings and keys) in one file, encrypted with a password you choose, under Settings › Backups. Restore it on the first screen of a new HassFleet and your connectors come back without a new key.",
      "Fixed: a wrong password when you changed your password, recovery codes or passkeys sent you to the login screen while you were still logged in.",
      "Fixed: HassFleet could copy an old backup again and again after you deleted newer ones from an instance.",
      "Connectors do not need this update.",
    ],
  },
  {
    version: "0.9.1",
    notes: [
      "HassFleet moved to github.com/BlameTheDNS/HassFleet. The old address still forwards there, so the apps keep updating from the app store.",
      "Using Docker? Change the image to ghcr.io/blamethedns/hassfleet (and ghcr.io/blamethedns/hassfleet-connector for connectors). New versions are no longer published under the old name.",
    ],
  },
  {
    version: "0.9.0",
    notes: [
      "Health on every instance: disk, memory and processor use, devices that do not respond and batteries that run low. Fleet has a Health column, and you can get a notification when a disk fills up or a battery runs low.",
      "Log: the errors and warnings Home Assistant logged since it started, with Show all for every line.",
      "Back up now… on an instance, or for several at once from the backup button at the top of Fleet.",
      "HassFleet can keep copies of backups off the instance: switch it on in an instance's Backups card, and choose how many to keep under Settings › Backups. For instances with a connector, first turn on Allow backup copies in the connector's configuration there.",
      "Update the connectors to 0.9.0 for health, log and backups on instances that use a connector.",
    ],
  },
  {
    version: "0.8.0",
    notes: [
      "Restart from HassFleet: Restart… in the ⋮ menu and on the instance page restarts Home Assistant, restarts it in safe mode, or reboots the machine (Home Assistant OS and Supervised).",
      "Home Assistant checks its configuration first and does not restart when it is not valid; HassFleet shows why.",
      "While it restarts you see Restarting, and Activity tells you when it is back and how long it took, or that it did not come back.",
      "Restart several instances from the restart button at the top of Fleet. HassFleet does them one at a time and stops if one does not come back.",
      "Update the connectors to 0.8.0 to restart instances that use a connector.",
    ],
  },
  {
    version: "0.7.3",
    notes: [
      "Check now no longer says the app store was not reloaded. Home Assistant reloads it by itself when HassFleet refreshes the updates, for every connector type and without an administrator. The old way is blocked by the Supervisor since August 2026.",
      "Connection shows which Home Assistant user HassFleet acts as (Supervisor for the connector app) and whether that user is an administrator. An administrator is only needed to see repairs and logs.",
      "Update the connectors to 0.7.3. Connectors 0.6.0 to 0.7.0 stop before Home Assistant looks for new versions.",
    ],
  },
  {
    version: "0.7.2",
    notes: [
      "HassFleet checks whether the token belongs to a Home Assistant administrator. A new direct instance with a token of someone else is refused, with what to do instead.",
      "Connection shows Token: Not an administrator when that is the case, with how to fix it.",
      "Direct instances have Access token in the ⋮ menu to replace the token. HassFleet checks the new one before saving it.",
      "Update the connectors to 0.7.2 to see the token check for instances with a connector.",
    ],
  },
  {
    version: "0.7.1",
    notes: [
      "Check now no longer stops when Home Assistant refuses to reload the app store because the token belongs to a user who is not an administrator. It still makes Home Assistant look for new versions, so a new Home Assistant version shows up.",
      "After Check all instances now, the message names the instances that had a problem and says why.",
      "The messages about an older connector are shown again instead of \"operation not allowed\".",
      "Update the connectors to 0.7.1 for the first point.",
    ],
  },
  {
    version: "0.7.0",
    notes: [
      "Tap a repair to see what is wrong: the explanation and the warnings and errors Home Assistant logged for that integration, with buttons to copy them, open the logs, or open the right page in Home Assistant.",
      "Updates that Home Assistant cannot install, such as NAS packages, have their own block with a button to open the device and a button to skip them.",
      "The ⋮ menu has Open Home Assistant and Repairs. HassFleet also finds the address through Home Assistant Cloud and the local network, and you can set it yourself under Home Assistant address.",
      "Update the connectors to 0.7.0 to see the log lines and skip updates.",
    ],
  },
  {
    version: "0.6.0",
    notes: [
      "Check now really looks for new versions: Home Assistant reloads its app store and refreshes every update, so a new connector shows up right away instead of hours later.",
      "When a connector is older than HassFleet, HassFleet makes that instance look for the new version by itself.",
      "Updates that cannot be installed from Home Assistant, such as NAS packages, are no longer shown as selected.",
      "One-time step: on instances with an older connector, choose Check for updates in Home Assistant's app store once and update the connector to 0.6.0.",
    ],
  },
  {
    version: "0.5.0",
    notes: [
      "Notifications: get told when an instance is offline, an integration fails to set up, an update is done or did not work, new updates come in, a backup is too old, or someone fails to sign in.",
      "Send them to your phone through Home Assistant's notify service, or by e-mail through your own mail server.",
      "Choose under Settings › Notifications what you want to hear about; each channel has a test button.",
      "Alerts that come in together are bundled into one message.",
      "Update the connector on the instance that sends notifications to 0.5.0.",
    ],
  },
  {
    version: "0.4.0",
    notes: [
      "Integrations that failed to set up, such as a cloud integration that cannot reach its service, show up under Repairs and in the activity log. Update the connector to see them.",
      "An update no longer stays on Updating after it is done. The activity log says what was updated and what was not.",
      "When the connector's own update is selected with others, it is installed last so it does not cut the others off.",
      "Settings is a list like in Home Assistant, with People, Connectors, Appearance, Security and About.",
      "Users are now called People and live under Settings.",
      "What's new shows after an update, and About lists every version.",
      "Smaller app logos in the Home Assistant app store.",
    ],
  },
  {
    version: "0.3.0",
    notes: [
      "Invite people with a one-time link. They choose a username and password and set up two-factor sign-in.",
      "Put instances in groups such as Family or Customers, and give people View, Update or Manage rights per group or instance.",
      "People only see the instances they have rights for.",
      "Admins can make a reset link for someone who lost their password or phone.",
    ],
  },
  {
    version: "0.2.0",
    notes: [
      "Two-factor sign-in with an authenticator app is required, with 10 recovery codes.",
      "Sign in with a passkey when HassFleet is opened over HTTPS.",
      "A new install asks for the setup code from the HassFleet log.",
      "The activity log shows who did what, and from which address.",
    ],
  },
  {
    version: "0.1.2",
    notes: [
      "Double-click an instance for its own page with system, connection and activity details.",
      "Open Home Assistant from the instance menu and page.",
      "Light, dark or follow-system theme.",
    ],
  },
  {
    version: "0.1.1",
    notes: [
      "The Add instance guide shows the address connectors dial, and lets you change it.",
      "Copy buttons work over plain HTTP.",
    ],
  },
  { version: "0.1.0", notes: ["First version."] },
];
