# Locket — Features

## The one-liner

**Locket is the case you carry your PocketBase fleet in.**

PocketBase gives you "Supabase in your pocket" — a self-hosted backend that's
yours to walk with. ([PocketBase](https://pocketbase.io) is the open-source
backend-as-a-service this tool builds on — an independent project, not
affiliated with Locket or Atensai.) But once you have several projects, each
with its own admin at its own subdomain, there's no single place to see them
all. Locket fills that gap: a beautiful, self-hosted dashboard for managing
*all* your PocketBase instances at a glance.

## What it does

- **Fleet overview** — every instance, its status, at a glance
- **Health** — green/red per instance (`/api/health`)
- **Ops at a glance** — uptime, disk usage, backups, and PocketBase version
- **Status history** — a rolling sparkline of each instance's health
- **Logs** — `journalctl` per instance, with level filter + live follow
- **Deploy / Restart** — one-click per project (wraps `deploy.sh` / systemd)
- **One-click update** — the version banner's *Update now* runs the updater on the server and reloads when the new version is up
- **New Project wizard** — create an instance from the dashboard: name, port (a free port is suggested) and an optional domain with a **DNS pre-check** (does that hostname already point at this server?). An optional **superuser** is created right after provisioning with the official `pocketbase superuser upsert` CLI — leave the password blank and Locket generates a strong one for you
- **Starter schemas** — pick a blueprint in the wizard and its collections exist the moment the instance boots: **Waitlist** (public signup capture, admin-only reads), **Notes** (private, superuser only) or **SaaS base** (users + owner-scoped organizations and projects). They are plain `pb_migrations` files PocketBase applies itself — edit them in Admin UI → Collections, or add your own template folder to `<pbhome>/schema-templates/`
- **Backups** — PocketBase's own backup system, from the dashboard: **Backup now**, a **cron schedule + retention** (saved into PocketBase's backups settings — PocketBase runs it itself), and **download / restore** of any archive. Locket never tars a live `data.db`; a restore takes a safety backup first, stops the instance, swaps the archive's database files in, clears stale SQLite WAL files, starts and health-checks — rolling back automatically if it doesn't come up. Talks to the instance's official backup API through a dedicated `locket-backup@<name>.local` superuser created with `pocketbase superuser upsert`
- **PocketBase upgrades** — when a newer official PocketBase release exists the dashboard shows a banner; one click upgrades the shared binary with a **pre-upgrade backup** of every instance, a **canary** start of one instance first, then the rest — and **automatic rollback** to the previous binary if any instance doesn't come back healthy. Official release binary only; the previous one is kept as `pocketbase.prev`
- **Per-instance secrets** — every new instance gets its own random `PB_ENCRYPT_KEY` (mode-600 key file); existing instances keep their key when configs are regenerated
- **Connect card** — once a project is live: Admin UI / API / health links, superuser credentials (a generated password is shown once, never stored) and a copy-ready JavaScript SDK snippet
- **Deep-links** — jump straight into each instance's native admin (`/_/`)
- **Access-key auth** — first-run setup + login, hashed keys, update checker
- **Settings** — change your access key, see server paths, copy the update command
- **Demo mode** — `locket --demo` serves a seeded sample fleet (fake data) to try the dashboard without PocketBase or systemd
- **`locket init`** — bootstrap a bare server: official PocketBase release binary, starter `projects.conf`, project template, `pocketbase` user, backup dir

## What it deliberately is NOT

- Not a fork of PocketBase
- Not a replacement for PocketBase's admin UI
- Not a hosted SaaS (it's self-hosted, like the thing it manages)

## How Locket treats PocketBase

Locket is a companion, not a fork. It only uses surfaces PocketBase documents
for app authors and operators:

- runs PocketBase's **official release binary** (never a patched build)
- uses its official CLI/API (e.g. `pocketbase superuser upsert`, `migrate up`,
  the backups API) and documented environment variables (`PB_ENCRYPT_KEY`)
- adds standard `pb_migrations` files — PocketBase itself runs them
- reads metrics with systemd / journalctl / the filesystem; it never writes
  PocketBase's SQLite files behind a running instance
- deep-links to the native `/_/` admin instead of re-implementing it

## The story

> *"PocketBase is Supabase in your pocket — it's yours, walk with it. Locket is
> the beautiful case you put it in."*

## Screenshots

![PocketBase upgrade — live log: verified official binary, pre-upgrade backups, canary instance, all instances healthy on the new version](assets/screenshots/pb-upgrade.png)

![Backups modal — backup now, cron schedule + retention, list with download/restore](assets/screenshots/backups.png)

![Connect card — endpoints, superuser credentials and SDK snippet for a freshly created instance](assets/screenshots/connect-card.png)

![Logs drawer — per-instance journal output with level filter, line count, follow, copy and refresh](assets/screenshots/logs-drawer.png)

![Settings — change access key, server paths, copyable update command, docs links](assets/screenshots/settings.png)

## Status

v0.7.4 — active development. See the [README](https://github.com/atensaiadmin/locket/blob/main/README.md) and
[CHANGELOG](https://github.com/atensaiadmin/locket/blob/main/CHANGELOG.md) for the current feature set.
