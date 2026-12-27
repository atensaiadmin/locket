---
template: home.html
hide:
  - navigation
  - toc
---

## What it does

<div class="lx-grid" markdown>

<div class="lx-card" markdown>
:material-view-dashboard:{ .lx-card__icon }

### Fleet overview

Every PocketBase instance on your server at a glance — status, port, domain, and the running PocketBase version.
</div>

<div class="lx-card" markdown>
:material-heart-pulse:{ .lx-card__icon }

### Health & history

Live up/down status per instance, plus a rolling health-history sparkline so you can tell whether it flapped recently.
</div>

<div class="lx-card" markdown>
:material-server:{ .lx-card__icon }

### Ops without SSH

Uptime, disk usage, and backup status per instance — the routine checks, without opening a terminal.
</div>

<div class="lx-card" markdown>
:material-text-box-search:{ .lx-card__icon }

### Logs

Per-instance `journalctl` logs right in the dashboard — filter by level, or follow output live.
</div>

<div class="lx-card" markdown>
:material-rocket-launch:{ .lx-card__icon }

### Deploy & restart

Ship an update (`git pull` + migrate + restart) or bounce a single instance with one click.
</div>

<div class="lx-card" markdown>
:material-plus-box-multiple:{ .lx-card__icon }

### Add a project

Create a new PocketBase instance from the dashboard — name, port and an optional domain; Locket suggests a free port and scaffolds the folder, systemd unit, and (with a domain) the Caddy site.
</div>

<div class="lx-card" markdown>
:material-open-in-new:{ .lx-card__icon }

### Deep links to `/_/`

Jump straight into each instance's native PocketBase admin. The workbench stays PocketBase's own.
</div>

<div class="lx-card" markdown>
:material-key-variant:{ .lx-card__icon }

### Access-key auth

First-run setup, hashed keys, and an update checker — safe to put on your own domain.
</div>

</div>

## Install on your PocketBase server

One command, run as root on the server that already runs PocketBase (Linux + systemd):

=== "Localhost only"

    ```bash
    curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh \
      | sudo bash
    ```

    Installs to `/opt/locket` and binds to `127.0.0.1:8090` — reach it through an SSH tunnel.

=== "Public domain"

    ```bash
    curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh \
      | sudo bash -s -- --domain locket.example.com
    ```

    Adds a Caddy site with automatic HTTPS for `locket.example.com`.

=== "Preset key"

    ```bash
    curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh \
      | sudo bash -s -- --domain locket.example.com --token mysecret
    ```

    Pre-sets the access key instead of generating one.

<div class="lx-note" markdown>
**Requirements:** a server running PocketBase with a `projects.conf`, and systemd.
Prefer a release zip? Unzip it and run `sudo bash install.sh`. Locket only works
where PocketBase already runs — it never bundles or modifies it.
**Just looking?** Run a release binary with `./locket --demo` — a seeded sample
fleet, no PocketBase needed. **Bare server?** `sudo /opt/locket/locket init`
downloads the official PocketBase release and creates the config, template and
user for you.
</div>

## Documentation

<div class="lx-grid" markdown>

<div class="lx-card" markdown>
:material-book-open-variant:{ .lx-card__icon }

### [Overview](overview.md)

What Locket is, the idea behind it, and the documentation map.
</div>

<div class="lx-card" markdown>
:material-format-list-checks:{ .lx-card__icon }

### [Features](features.md)

The full feature tour — fleet overview, ops, logs, actions, auth, and what Locket is not.
</div>

<div class="lx-card" markdown>
:material-map-marker-path:{ .lx-card__icon }

### [Quick start](quickstart.md)

Install, first login, adding a project, updating, and verifying it works.
</div>

<div class="lx-card" markdown>
:material-lifebuoy:{ .lx-card__icon }

### [Troubleshooting](troubleshooting.md)

Symptom → fix: forgotten access key, empty dashboard, down instances, Caddy/HTTPS, updates.
</div>

</div>

<p class="lx-fineprint">
Locket manages <a href="https://pocketbase.io" target="_blank" rel="noopener">PocketBase</a> instances — the
open-source backend-as-a-service by Gani Georgiev (MIT). Locket is an independent project:
not affiliated with or endorsed by PocketBase.
</p>

