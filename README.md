<p align="center">
  <img src="web/src/assets/icon2.svg" alt="Locket logo" width="96" height="96" />
</p>

<h1 align="center">Locket</h1>

<p align="center">
  <em>The case you carry your PocketBase fleet in.</em>
</p>

<p align="center">
  <a href="https://github.com/atensaiadmin/locket/releases"><img alt="Release" src="https://img.shields.io/github/v/release/atensaiadmin/locket?style=flat-square" /></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green?style=flat-square" /></a>
  <a href="https://github.com/atensaiadmin/locket/actions"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/atensaiadmin/locket/ci.yml?style=flat-square" /></a>
</p>

<p align="center">
  <img src="docs/assets/dashboard.png" alt="Locket dashboard — healthy PocketBase instances plus one down with its reason, uptime, disk, backups, status history, and Logs / Restart / Deploy buttons (demo mode)" width="900" />
</p>

**Locket** is a self-hosted control plane / fleet dashboard for PocketBase.
It sits *on top of* running PocketBase instances — it never forks or bundles
PocketBase, and it only works where PocketBase is already running.

- **Not a fork.** Locket reads config, checks health, runs your own scripts.
- **Not a clone.** It's a fleet layer — the native `/_/` admin stays the workbench.
- **Independent.** Built by Atensai; not affiliated with or endorsed by PocketBase (MIT).

## What it does

- **Fleet overview** — every PocketBase instance on your server, at a glance
- **Health** — live up/down status per instance
- **Ops at a glance** — uptime, disk usage, backups, and PocketBase version per instance
- **Status history** — a rolling sparkline of each instance's health
- **Logs** — view `journalctl` logs per instance, with level filter + live follow
- **Actions** — deploy (`git pull` + migrate + restart) and restart, one click
- **Add project** — create a new instance from the dashboard: name, port (suggested for you), optional domain with a DNS pre-check, optional superuser created with the official `pocketbase superuser upsert` CLI (blank password is generated and shown once) — then a connect card with Admin/API links and a copy-ready SDK snippet
- **Starter schemas** — optional blueprints applied as plain `pb_migrations` on first boot: **Waitlist** (public signup capture), **Notes** (private), **SaaS base** (users + owner-scoped organizations and projects)
- **Backups** — PocketBase's own backup system from the dashboard: backup now, cron schedule + retention (PocketBase runs it), download and restore with a safety snapshot and automatic rollback — never a tar of a live `data.db`
- **PocketBase upgrades** — banner when a newer official release exists; one click: verify the official binary, pre-upgrade backups, swap with `pocketbase.prev` kept, canary one instance, restart the rest, automatic rollback on health failure
- **Per-instance secrets** — each new instance gets its own random `PB_ENCRYPT_KEY`; existing keys are never rotated
- **Deep-links** — jump straight into each instance's native admin (`/_/`)
- **Access-key auth** — first-run setup, login, hashed keys, update checker, and a **Settings** panel to change the key and see server paths
- **`locket init`** — bootstrap a bare server: official PocketBase release binary, starter `projects.conf`, project template, `pocketbase` user, backup dir

## Installation (one command)

Run as **root** on the server that already runs PocketBase (Linux + systemd):

```bash
# loopback only (default) — reach it through an SSH tunnel
curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh | sudo bash

# expose publicly via Caddy (adds auto-HTTPS; point the domain at this server in DNS)
curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh \
  | sudo bash -s -- --domain locket.example.com

# optionally pre-set the access key at install
curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh \
  | sudo bash -s -- --domain locket.example.com --token mylongsecret
```

Prefer a release zip? Unzip it and run `sudo bash install.sh` with the same flags.

That downloads the matching release binary, installs it to `/opt/locket`,
creates a systemd service, and (optionally) wires it into Caddy. At the end it
runs `locket check` and prints your dashboard URL and next steps.

**Requirements:** a server running PocketBase with a `projects.conf`
(`/opt/pocketbase/projects.conf`), and systemd (any modern Linux). Available
flags: `--domain`, `--token`, `--addr`, `--config`, `--pbhome`, `--version`
(see `install.sh --help`).

> **No domain?** Skip `--domain`: Locket binds to `127.0.0.1:8090` only, so you
> reach it through an SSH tunnel — you can add a domain later without
> reinstalling. See [docs/quickstart.md](docs/quickstart.md).

### Try it without installing

Grab a binary from [releases](https://github.com/atensaiadmin/locket/releases)
and run it in demo mode — a seeded sample fleet (fake data, nothing on your
machine is touched), no PocketBase or systemd needed, no access key:

```bash
./locket --demo
# open http://127.0.0.1:8090
```

## Quick start

1. Install (above)
2. Open `http://127.0.0.1:8090` (via the SSH tunnel) or your configured domain
3. See your fleet; click **Logs** to troubleshoot, **Deploy** to ship updates

Full guide: [docs/quickstart.md](docs/quickstart.md)

## Updating

Locket ships a self-updater for the server:

```bash
bash /opt/locket/scripts/update.sh                  # to the latest release
bash /opt/locket/scripts/update.sh --version 0.5.4  # to a specific version
```

It downloads the matching release zip from GitHub, replaces the binary,
rewrites the systemd unit (preserving your access key, config path, listen
address and PocketBase home), and restarts. Needs a published release — see
[releases](https://github.com/atensaiadmin/locket/releases).

You can also click **Update now** on the dashboard's "new version available"
banner — it runs the same updater on the server and reloads when the new
version is up (log: `/opt/locket/update.log`).

## Documentation

- **Docs site:** https://atensaiadmin.github.io/locket/
- [Overview](docs/overview.md)
- [Features](docs/features.md)
- [Quick start](docs/quickstart.md)
- [Troubleshooting](docs/troubleshooting.md) — common fixes (forgotten access key, empty dashboard, down instances, Caddy/HTTPS, updates)

## Development

```bash
# frontend (React + Vite) → web/dist
cd web && npm install && npm run build

# Go tests
cd server && go test ./...

# single binary with the UI embedded → ./locket
./build.sh

# try it with a seeded sample fleet (no PocketBase needed)
./locket --demo
```

CI runs `go vet`, `go test`, the web build, `mkdocs build --strict` and a
`bash -n` pass over `scripts/` on every push to `main` and every pull request.

## Credits

Locket manages [PocketBase](https://pocketbase.io) instances — the open-source
backend-as-a-service by [Gani Georgiev](https://github.com/ganigeorgiev)
(MIT). PocketBase runs standalone; Locket is an independent companion tool that
works only where PocketBase is already running.

## License

MIT. Independent project — not affiliated with or endorsed by PocketBase.
