# Locket — Quick Start

Get Locket running on a server that already has PocketBase (with a
`projects.conf` at `/opt/pocketbase/projects.conf`).

> **Just looking?** Run a release binary with `./locket --demo` — it serves a
> seeded sample fleet on `http://127.0.0.1:8090` (fake data, no PocketBase or
> systemd needed, no access key) so you can try the dashboard first.

## 1. Install (one command)

Run as **root** on the server that already runs PocketBase (Linux + systemd):

```bash
# Loopback only (default) — reach it through an SSH tunnel:
curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh | sudo bash

# Or expose it on a public domain (adds a Caddy site with automatic HTTPS):
curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh \
  | sudo bash -s -- --domain locket.example.com

# Optionally pre-set your access key at install:
curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh \
  | sudo bash -s -- --domain locket.example.com --token mylongsecret
```

(Prefer a release zip? Unzip it and run `sudo bash install.sh` with the same flags.)

`install.sh` downloads the matching release binary to `/opt/locket`, creates a
systemd service (`locket.service`), starts it, (optionally) wires Caddy, then
runs `locket check` and prints your dashboard URL and next steps.

| Flag | Env var | Default | What it does |
| --- | --- | --- | --- |
| `--domain X` | `DOMAIN` | — | public hostname; adds a Caddy site with auto-HTTPS |
| `--token X` | `TOKEN` | generated when public | access key to pre-configure |
| `--addr X` | `ADDR` | `127.0.0.1:8090` | listen address (loopback only by default) |
| `--config X` | `CONFIG` | `/opt/pocketbase/projects.conf` | path to `projects.conf` |
| `--pbhome X` | `PB_HOME` | directory of `projects.conf` | PocketBase home dir |
| `--version X` | `VERSION` | latest release | release to install |

> **No domain? No problem.** Skip `--domain` — Locket binds to `127.0.0.1:8090`
> only, so nothing is exposed; you reach it via an SSH tunnel (next step). The
> SSH key + access key are your security. You can add a domain later (see below)
> without reinstalling.

> **Public domain = automatic access key.** When `--domain` is used (or `--addr`
> binds all interfaces) and no `--token` is given, the installer generates one,
> prints it, and saves it to `/opt/locket/access-key.txt`.

### Fresh server? Bootstrap PocketBase with `locket init`

If this server doesn't have PocketBase yet, let Locket create the home everything
else expects:

```bash
sudo /opt/locket/locket init                                # latest PocketBase + starter config + template
sudo /opt/locket/locket init --dry-run                      # show what it would do, change nothing
sudo /opt/locket/locket init --pocketbase-version 0.40.6    # pin a PocketBase version (or: keep)
```

It downloads the **official PocketBase release binary** to
`/opt/pocketbase/pocketbase` (never a patched build), writes a starter
`projects.conf`, creates `project-template/` (scaffold for new instances) and the
`pocketbase` system user, makes `/var/backups/pocketbase`, and checks
Caddy/systemd. It's idempotent — re-run it any time. Then continue below.

## 2. Open the dashboard

- **Localhost-only:** tunnel to it, then open the URL:
  ```bash
  ssh -L 8090:127.0.0.1:8090 root@<your-server>
  # then open http://127.0.0.1:8090 on your machine
  ```
- **With a domain:** open `https://locket.example.com` (after DNS points at the
  server).

## 3. Set your access key (first visit)

The first time you open Locket it shows **"Set your access key"** — mirroring
PocketBase's "create first admin" flow. Pick a key, and you're in. Future visits
ask for that key.

- If you passed `--token` (or the installer generated one for a public domain), use that key instead of creating one.
- You can change the key later from **Settings** in the dashboard (not when the
  key comes from `LOCKET_TOKEN` — edit the systemd unit instead, e.g.
  `sudo systemctl edit locket` then `sudo systemctl restart locket`).
- Keys are stored **hashed** on the server (SHA-256, owner-only file).

## 4. See your fleet

The dashboard lists every instance in `projects.conf`: live health, ops
(uptime / disk / backups / PocketBase version), a status-history sparkline,
logs (`journalctl` per instance), and **Deploy / Restart** actions.

## 5. Add a project

Hit **＋ New Project** — the wizard has three optional helpers on top of name and
port (Locket prefills the first free port it finds):

- **Check DNS** (with a domain) — resolves the domain and compares it with this
  server's public IP, so a wrong or missing A record shows up *before* Caddy
  fails to get a certificate. Informational only: you can still create first
  and fix DNS later.
- **Starter schema (optional)** — pick a blueprint of starter collections and
  they're ready the moment the instance boots:

  | Starter | Collections | What you get |
  |---------|-------------|--------------|
  | **Blank** | — | Nothing — design your own schema in the admin UI |
  | **Waitlist** | `waitlist` | Public signup capture: anyone can POST, only admins read; unique email; `status` = waiting / invited / joined |
  | **Notes** | `notes` | Private notes: title, rich-text content, tags, pinned — superuser only |
  | **SaaS base** | `users`, `organizations`, `projects` | Multi-tenant start: users sign up, own organizations and projects; API rules scope every record to its owner |

  Blueprints are plain PocketBase migration files (`pb_migrations/*.js`) that
  PocketBase applies itself on first start — edit or delete them later in
  Admin UI → Collections, or drop your own folder into
  `<pbhome>/schema-templates/` to extend the list.
- **Superuser (optional)** — email + password. Once provisioning succeeds,
  Locket creates the PocketBase superuser with the official
  `pocketbase superuser upsert` CLI, so `/_/` is ready to sign in to. Leave the
  password blank and Locket generates a strong one for you.

Without a domain the instance is served on its port only; with one, Locket also
writes a Caddy site. Locket appends the project to `projects.conf`, scaffolds
the project folder from the template, regenerates systemd + Caddy configs (each
new instance gets its own random `PB_ENCRYPT_KEY`, also saved to
`<pbhome>/<name>/.pb_encrypt_key` with mode 600 — existing instances always keep
the key they already have), and starts the service.

When it's done a **connect card** appears at the top of the dashboard: Admin UI
link, API base URL, health endpoint, the superuser credentials (a generated
password is shown **once** — Locket never stores it) and a copy-ready JavaScript
SDK snippet. Dismiss it once you've saved what you need — the instance stays in
the fleet. You can of course still open `https://<domain>/_/` (or
`http://127.0.0.1:<port>/_/`) yourself.

![New Project wizard — name, port, optional domain with DNS check, starter schema picker, optional superuser](assets/screenshots/new-project.png)

![Connect card — admin/API/health endpoints, superuser credentials, SDK snippet](assets/screenshots/connect-card.png)

> **Caddy note:** New Project writes a Caddy site so the domain gets an https
> subdomain. If Caddy isn't running, the project is still created and serves on
> its port (no https subdomain) — Locket warns instead of failing.

## Backups

Every instance card has a **Backups** button:

- **Backup now** — asks PocketBase to create a backup with its own backup system:
  a consistent snapshot zip in `<pbhome>/<name>/data/backups/`. Locket never
  tars a live `data.db`.
- **Scheduled backups** — pick a preset (Hourly / Every 6h / Daily 03:00 /
  Weekly) or type any 5-field cron, set *Keep last*, and Save. Locket stores it
  in PocketBase's own backups settings (`backups.cron` + `backups.cronMaxKeep`),
  so PocketBase runs the schedule itself — no external cron.
- **Download / Restore** — download any archive through Locket, or restore it:
  Locket first takes a **safety backup of the current state**, stops the
  instance, swaps the archive's database files into the (stopped) data dir,
  clears stale SQLite WAL files, starts the instance and waits for a health
  check — **rolling back automatically** if it doesn't come up. Undo a restore
  by restoring the safety backup.

![Backups modal — backup now, schedule, list with download and restore](assets/screenshots/backups.png)

> Locket talks to each instance's official backup API with a dedicated
> superuser (`locket-backup@<name>.local`) that it creates on first use with
> `pocketbase superuser upsert`. Its random password is stored root-only in
> `<pbhome>/<name>/.locket-backup.json` and never shown.

## Upgrading PocketBase

When a newer **official PocketBase release** exists, a blue banner appears under
the header: *PocketBase vX is available — your instances run vY*, with an
**Upgrade…** button. The dialog shows exactly what will happen, then runs it
with a live log:

1. download the official PocketBase release from GitHub and verify the binary
   (`--version`) — never a patched build
2. take a **pre-upgrade backup** of every responding instance (PocketBase's own
   backup API)
3. stop all instances and swap the shared binary — the previous one is kept as
   `<pbhome>/pocketbase.prev`
4. **canary**: start ONE instance first and wait until it reports healthy
5. start the remaining instances and wait until every one is healthy
6. if anything fails: the previous binary is put back and everything is
   restarted — **automatic rollback**

![Upgrade log — official binary verified, pre-upgrade backups, canary instance, all instances healthy on the new version](assets/screenshots/pb-upgrade.png)

> Nothing is upgraded automatically and the banner only appears when a newer
> release exists. The same flow is available over the API:
> `POST /api/pocketbase/upgrade` with `{"version":"0.40.6"}` (any version laid
> out as `X.Y.Z`), then poll `GET /api/pocketbase/upgrade` for the log.

## Updating

On the server:

```bash
bash /opt/locket/scripts/update.sh                  # to the latest release
bash /opt/locket/scripts/update.sh --version 0.5.4  # to a specific version
```

`update.sh` downloads the matching release zip, replaces the binary, rewrites
the systemd unit (**preserving your access key**), and **restarts the service**
so the new version actually loads. `install.sh` also keeps a fresh copy of
itself at `/opt/locket/scripts/`, so running the update from there always uses
the latest installer — you never need to re-download a zip to update.

Or from the dashboard: when a newer release exists, the amber banner shows
**Update now**. It starts the same updater on the server (in a transient
systemd unit so the restart doesn't kill it), then the page reloads once the
new version answers. The updater's output goes to `/opt/locket/update.log`.

![Update banner with the Update now button](assets/screenshots/update-banner.png)

## Verify it works

On the server:

```bash
systemctl status locket                    # should show: active (running)
curl -s http://127.0.0.1:8090/api/health   # {"message":"API is healthy.",...}
/opt/locket/locket check                   # config, tools, access key + per-instance health
```

`locket check` is the quickest way to diagnose a problem: it validates
`projects.conf` (including malformed lines and their line numbers), shows the
PocketBase binary / systemctl / journalctl / Caddy it can see, and pings each
instance's `/api/health`. Add `--config`, `--pbhome` or `--health=false` as needed.

Then open the dashboard (step 2): you should see the fleet table with your
instances, and the header shows the running Locket version. The "update
available" banner only appears when a newer release exists — if you just
updated and the banner is gone, you're on the latest.

> **Updated but still on the old version?** Older installers didn't restart an
> already-running service, so the new binary was downloaded but not loaded. Run
> `systemctl restart locket` once — a fresh Main PID in `systemctl status` means
> the new binary is running. From v0.5.2 onward, updates restart automatically
> (and `install.sh` installs the latest `update.sh` to `/opt/locket/scripts/`).

## Adding a domain later (no reinstall)

Locket doesn't care about the domain — **Caddy** does. To expose it later:

```bash
# 1. Add a Caddy site (append to /etc/caddy/Caddyfile):
#    locket.example.com {
#        reverse_proxy 127.0.0.1:8090
#    }
# 2. Reload Caddy:
systemctl reload caddy
# 3. At your DNS provider: A record  locket  →  <server IP>  (grey cloud / DNS-only)
```

Or re-run the installer with `--domain locket.example.com` (the same `curl … | sudo bash -s -- --domain …` command) — it's idempotent, preserves your settings and skips the Caddy site if it already exists.

## Removing

```bash
bash uninstall.sh
```

Removes the service, binary, and Caddy entry. **Never touches your PocketBase
instances** in `/opt/pocketbase`.

It finds the Caddy site by the upstream address recorded in the service's
`--addr` (default `127.0.0.1:8090`), so other Caddy sites are left alone.
Installed with non-default paths? Pass the same variables `install.sh` used:
`INSTALL_DIR`, `SYSTEMD_DIR`, `CADDY_DIR` (and `UPSTREAM` if the unit is
already gone).

---

Something not working? See [Troubleshooting](troubleshooting.md) — it covers a
forgotten access key, an empty dashboard, down instances, Caddy/HTTPS issues
and update problems.

