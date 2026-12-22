# 0458. A Home Assistant app

- Status: Accepted (Griff, 2026-12-21: "Merge #590 and #591"). Released in v0.432.0, which was published on 2026-12-22 as files to try; in the repository and registry of 0459 since v0.433.0, the same day (a first candidate. Run on one Home Assistant OS test machine, a virtual one: see "On Home Assistant")
- Date: 2026-12-20
- Proposed by: Griff ("someone with Home Assistant OS, a spare OpenWrt AP and a phone should be able to add our repository, install Aeolus Wi-Fi Manager, start it, open the web interface, adopt the AP"). Written up by Claude
- Refines: 0456 (a container image), 0457 (the image checked), 0455 (the address APs are told to use), 0316 (release files)

## Context

A home that runs Home Assistant OS has a small server that is always on, and no shell on it. Home Assistant installs software there as apps (what it called add-ons): a container, a manifest, and a page with **Start**, **Open Web UI**, **Configuration** and **Log**. Uptime Kuma is installed that way by many.

The manager is one static program and one directory (0456). Nothing about it needs changing to run there. What is needed is the packaging, and an adapter between Home Assistant's options and the manager's own first start.

## Decision

- **Where it lives:** `deploy/homeassistant/` holds a Home Assistant app repository: `repository.yaml`, and the app in `aeolus/`. It is packaging only. The manager in it is a release's own file, unchanged: there is no second manager.
- **The icon and the logo** are the mark of the manager's own header, drawn by `deploy/homeassistant/icon.py` from the mark's numbers.
- **How an app is made:** `deploy/homeassistant/make.sh --from <release files>` checks the release files against their SHA256SUMS, puts the manager of each architecture beside the app's files, and stamps the release's version. What it makes, Home Assistant builds with nothing fetched but the base image, jq and curl. A tag that is not a release makes an app whose name says it is a test build.
- **The image is the app's own,** Alpine as the container image's. It is not built on the image of 0456, which declares a volume at /var/lib/aeolus: Home Assistant would give that a volume of its own beside /data, outside its backups.
- **State:** everything the manager keeps is in `/data/aeolus`, the app's own data, which Home Assistant keeps over updates and backs up. `/var/lib/aeolus` and `/etc/aeolus` are links into it, so the manager's commands find their defaults.
- **Who runs what:** Home Assistant starts the container as root and makes /data root's. `run.sh` gives `/data/aeolus` to the manager's user, uid 10001, and starts the manager as that user. The manager is never root. The options stay root's: the manager cannot read the password in them. Nor is it handed the Supervisor's token.
- **Modes, at every start:** everything in `/data/aeolus` is made the manager's alone. Home Assistant's restore keeps each file's owner and not its mode: the secret key and the SSH key come back readable by all, and the manager refuses to start on such a key.
- **Options:** `organization` (Home), `admin` (admin), `admin_password` (required, no default), `address` (optional, not listed until set).
  - The first start makes the Org from them. The password goes to `aeolus init` on its standard input: it is in no argument, no environment, no file of the manager's and no log.
  - Home Assistant itself refuses to start the app with no password, and says which option is missing. One under 12 characters the adapter refuses, and says what to set.
  - Once there is a database, organization, admin and password are read no more. Changing them makes no second Org, no key and no certificate. The password cannot be cleared from the options afterwards, as a required option: changed in Aeolus, the one in the options is a leftover that opens nothing.
  - `address` is where APs reach the manager. Not set, the adapter asks the Supervisor for this host's address, and for the port the manager is published on. That is the app's one use of the Supervisor's API, with the default role, over the socket Home Assistant gives the app.
- **The network:** one port, TCP 8443, for the pages and the APs. `webui` opens it. No ingress: an AP checks the manager's own certificate, so nothing may end TLS in front of it. No host network, no added privileges.
- **Adding an AP:** the log says the line to run on the AP, with the address and the certificate's fingerprint, at every start, as the installer prints it elsewhere.
- **Backups:** `backup: cold`. The app is stopped while it is backed up, so its databases are copied at rest. The feed caches are left out.
- **What is off,** as in the container image: the manager's updater, multicast DNS, the DHCP relay and option 224 listeners, TFTP.

## Checked

`deploy/homeassistant/check.sh` builds the app and starts it as Home Assistant would, **without Home Assistant**: a volume as /data with a root-owned options.json, and a made-up Supervisor for the address. With podman 5.4.2 on x86-64, from the v0.429.0 release files, 15 checks passed; and the same 15 for the arm64 app with `--arch aarch64`, **emulated** (qemu-user on the x86-64 host, not arm64 hardware):

- the image carries Home Assistant's labels and declares no volume;
- a first start with no password, a short one, or no address to give is refused, and makes nothing;
- the manager is the container's first process, as uid 10001; the options stay root's alone and the manager's user cannot read them;
- the admin signs in with the options' password; `/install` names the options' address; the log says the join line with the served certificate's fingerprint;
- the password is in no log, container setting, argument or environment;
- another Org, admin and password in the options change nothing;
- a copy of /data made at rest, on a new volume, its files' modes lost as Home Assistant's restore loses them, is the same manager, its keys private again;
- the manager is not handed the Supervisor's token;
- with no address set, the host's address and the published port are taken from the made-up Supervisor.

It found one fault as it was written: BusyBox `su` took the command's own flags for its own, so `mkdir -p` lost its `-p` and a second start failed. `su --` ends its options.

## On Home Assistant

Run on 2026-12-20 on one test machine made for it: Home Assistant OS 18.4 as a virtual machine (KVM, x86-64), Supervisor 2026.12.4, Core 2026.12.3, Docker 29.8.2. The app was put in the machine's local apps folder, and Home Assistant built it there. It was driven with the `ha` command and the Supervisor's API; no AP was joined to it, and nobody clicked through Home Assistant's pages. This is one virtual machine: no Raspberry Pi, no arm64, no other Home Assistant release.

Passed there:

- **Install:** found in the store as `local_aeolus`, built in 14 seconds, rated 5 of 6 by the Supervisor, not privileged, no host network, protected.
- **First start:** refused by Home Assistant with no password, naming the option. With one: the Org made, the admin signing in with it over the manager's own certificate, the manager uid 10001, /data root's (0755) and options.json root's alone (0600), the password in no log and no container setting.
- **The address:** none set, the adapter took the host's from the Supervisor, and `/install` names it; the certificate holds it.
- **Another port:** published on 9443, the log and `/install` say 9443; back on 8443 they say 8443.
- **Restart, rebuild, and the host restarted:** the same keys and certificate each time; after the host's restart the app came up by itself.
- **The watchdog:** the manager killed, Home Assistant started the app again within seconds. The manager frozen (SIGSTOP), Home Assistant said it missed its answer after about 2 minutes and restarted the app after about 4. Healthy, it was left alone: the watchdog takes the answer over the manager's own certificate.
- **A backup and a restore by Home Assistant:** a partial backup of the app took 2 seconds, the app stopped and started around it. After a change, the restore put the manager back to the backup's change number, with the same keys, the admin signing in. What was in the feed cache was left out of the backup, directories in it too.
- **A replacement:** the app uninstalled with its data, then the backup restored: Home Assistant built the app again and it was the same manager, 5 seconds to serving.
- **An update, and back:** the app made from main's head (`333fbfbf`) offered as an update; updated with Home Assistant's own backup first, 14 seconds to serving, the same manager on the newer program. That backup restored: the older program again, the same keys, the change made since gone. No schema changed between the two.
- **The icon, the logo and the documentation** are served by Home Assistant.

What it found, each mended on the branch and run again there:

- **A restore left the manager unable to start.** Home Assistant put the files back with their owner and without their modes, so the secret key was readable by all, and the manager refuses that. The app failed four times and stopped. The adapter now sets the modes at every start, and `check.sh` loses them the same way.
- **An option that is null counts as missing,** where the schema makes it optional too: the app could not be started with the address left empty. The address is no longer listed with a null; the password is plainly required.
- **The line to add an AP had no port** when the address had none: it pointed an AP at port 443. It says 8443 now.
- **The manager was handed the Supervisor's token** in its environment. It is unset before the manager starts.
- **The Supervisor's API over TCP is going away:** Home Assistant warned of it and raised an issue against the app. The adapter asks over the app's socket.

A backup of the app built on the device is 20 MB, nearly all of it the app's image, which Home Assistant keeps with a locally built app. The manager's own data in it was under 2 MB.

## Not yet, and not shown

- **Not seen in Home Assistant's pages:** the Configuration form, **Open Web UI**, the Log tab. The test machine has no Home Assistant user yet; the API says the web UI's address is `https://[HOST]:8443`. What a browser shows where Home Assistant is reached by a name the certificate does not hold is not seen either.
- **No AP has been joined** to a manager run this way.
- **A restore onto a host with another address** has not been run: the address APs are told changes, and the certificate must come to hold it (0455).
- **An update across a schema change,** and back.
- **arm64 hardware:** the arm64 app has run emulated only. Nothing has run on a Raspberry Pi, and no arm64 Home Assistant has installed it.
- **Where it is published:** 0459, accepted and carried out on 2026-12-22: a small repository of its own, `WiFiGUY512/aeolus-homeassistant`, and images built ahead and pulled. The local apps folder, with the app built on the device, stays as the way without it.
- **Getting back in:** `aeolus password` prints a temporary password to a terminal, and Home Assistant has none. Until the app has a way, it is another owner or a restored backup.
- **The join line is in the log, not on the manager's pages.** A page that says it would serve every install path.
- **A sidebar panel** (ingress) is a separate piece of work, apart from the APs' port.
