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
- **Add project** — create a new instance from the dashboard (name, port, optional domain; free port suggested)
- **Deep-links** — jump straight into each instance's native admin (`/_/`)
- **Access-key auth** — first-run setup + login, hashed keys, update checker
- **Settings** — change your access key, see server paths, copy the update command
- **Demo mode** — `locket --demo` serves a seeded sample fleet (fake data) to try the dashboard without PocketBase or systemd

## What it deliberately is NOT

- Not a fork of PocketBase
- Not a replacement for PocketBase's admin UI
- Not a hosted SaaS (it's self-hosted, like the thing it manages)

## The story

> *"PocketBase is Supabase in your pocket — it's yours, walk with it. Locket is
> the beautiful case you put it in."*

## Screenshots

![Logs drawer — per-instance journal output with level filter, line count, follow, copy and refresh](assets/screenshots/logs-drawer.png)

![Settings — change access key, server paths, copyable update command, docs links](assets/screenshots/settings.png)

## Status

v0.5.4 — active development. See the [README](https://github.com/atensaiadmin/locket/blob/main/README.md) and
[CHANGELOG](https://github.com/atensaiadmin/locket/blob/main/CHANGELOG.md) for the current feature set.
