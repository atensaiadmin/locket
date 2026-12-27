# Locket — Troubleshooting

Symptom → fix. Start with the one diagnostic that covers most cases:

```bash
/opt/locket/locket check
```

It validates `projects.conf` (with line numbers for errors), shows the PocketBase
binary / `systemctl` / `journalctl` / Caddy / backups it can see, reports the
access-key state, and pings each instance's `/api/health`. Add `--config`,
`--pbhome` or `--health=false` as needed.

## Requirements at a glance

| Piece | Needed for | Notes |
| --- | --- | --- |
| Linux + systemd | Locket itself | Service control, logs, uptime |
| PocketBase + `projects.conf` | The fleet list | Default home `/opt/pocketbase`; override with `--pbhome` / `--config` |
| `journalctl` | **Logs** button | Server-only feature (systemd) |
| Caddy | Domains / automatic HTTPS | Optional — instances still run on their ports without it |
| `/var/backups/pocketbase` | Backup counts | Optional — shows `–` when absent |

Locket must run on the same host as the PocketBase instances it manages.

---

## I forgot my access key

Locket stores only a **SHA-256 hash** in `/opt/locket/auth.json` — the key itself
cannot be read back. Try these, in order:

1. **The systemd unit** — if the installer generated the key (any install with
   `--domain` and no `--token`), it is in the unit in plain text:

    ```bash
    systemctl cat locket | grep LOCKET_TOKEN
    # Environment=LOCKET_TOKEN=...  <- that value is your access key
    ```

2. **The saved key file** — generated keys are also written to
   `/opt/locket/access-key.txt` (installs of v0.6.0+):

    ```bash
    sudo cat /opt/locket/access-key.txt
    ```

3. **The browser that was signed in** — DevTools → Application → Local Storage →
   `https://<your-locket-domain>` → the `locket.accessKey` entry.

If none of those exist, reset it with a systemd drop-in (`LOCKET_TOKEN`
overrides the stored hash):

```bash
KEY="$(openssl rand -base64 24 | tr -d '/+=' | head -c 32)"
sudo mkdir -p /etc/systemd/system/locket.service.d
printf '[Service]\nEnvironment=LOCKET_TOKEN=%s\n' "$KEY" | sudo tee /etc/systemd/system/locket.service.d/token.conf >/dev/null
sudo chmod 600 /etc/systemd/system/locket.service.d/token.conf
sudo systemctl daemon-reload && sudo systemctl restart locket
echo "New access key: $KEY"
```

Verify before you lose the output:

```bash
curl -s -o /dev/null -w '%{http_code}\n' \
  -H "Authorization: Bearer $KEY" http://127.0.0.1:8090/api/instances   # 200 = ok
```

!!! warning "Don't delete auth.json on a public domain"
    Renaming `/opt/locket/auth.json` re-enables the first-visit "set your access
    key" screen immediately. Because Caddy fronts Locket on loopback, anyone
    visiting the domain before you could claim it. Prefer the `LOCKET_TOKEN`
    reset above.

!!! note "Why can't I change the key in Settings?"
    When `LOCKET_TOKEN` is set (unit environment or drop-in), that value is the
    key — Settings can't override it. Change the line with
    `sudo systemctl edit locket` (or the drop-in file), then
    `sudo systemctl restart locket`.

---

## The dashboard says "Couldn't load your instances"

Locket couldn't read `projects.conf`. The red banner shows the exact error and a
hint; `locket check` shows the same.

- **Missing file** — create it (default `/opt/pocketbase/projects.conf`), one line
  per instance:

    ```text
    # <name>  <port>  [domain]      (domain is optional)
    myapp     8091    myapp.example.com
    journal   8092
    ```

- **Malformed line** — the error reports `file:line`, e.g.
  `projects.conf:2: expected "<name> <port> [domain]", got: "broken"`. Fix that
  line; comments start with `#`, blank lines are ignored.
- **No projects found** — the file exists but has no instance lines yet.

---

## An instance shows "down"

The card shows the check's reason (hover for the full message):

- **`connection refused`** — PocketBase isn't listening on that port. Check
  `systemctl status pocketbase-<name>` and `curl http://127.0.0.1:<port>/api/health`.
  Also confirm the port in `projects.conf` matches the one PocketBase serves on.
- **`timed out`** — the instance is slow or hung; check its logs.
- **`HTTP 500` / other status** — PocketBase answered, but `/api/health` isn't
  healthy.

---

## Logs says journalctl / logs are server-only

The Logs button reads `journalctl -u pocketbase-<name>`. That exists only on a
Linux host with systemd — Locket running elsewhere (e.g. a Mac for development)
shows a clear message instead of logs.

---

## Caddy / HTTPS / domain problems

- **DNS** — the domain's A record must point at the server. Use DNS-only (grey
  cloud) records; a proxying CDN in front of Caddy is a common cause of HTTP 525.
- **Caddy not running** — `systemctl status caddy`, `journalctl -u caddy -n 50`.
  Instances still work on their ports without Caddy; only HTTPS is missing.
- **Re-running the installer with `--domain` is idempotent** — it leaves an
  existing Caddy site untouched and just reloads Caddy.
- Check the generated site block with `cat /etc/caddy/sites/pocketbase.conf`
  (PocketBase instances) or the Locket block in `/etc/caddy/Caddyfile`.

---

## "Port … is already in use" when adding a project

The New Project form asks the server for the first free port
(`GET /api/projects/suggest-port`) and prefills it. If you type a port that is
already taken by another process, Locket refuses with a 409 instead of creating
a broken instance — pick a free port (the suggested one is always free at that
moment).

---

## New Project or Deploy doesn't work

Both run provisioning scripts from your PocketBase home:

- New Project → `$PB_HOME/scripts/add.sh` (which calls `generate.sh`)
- Deploy → `$PB_HOME/scripts/deploy.sh`
- Restart → `systemctl restart pocketbase-<name>`

`install.sh` installs those into `<pbhome>/scripts` from the release zip. If they
are missing, re-run the installer (or `update.sh`); `locket check` prints the
`pbhome` it expects. The action output panel shows the script's own output on
failure (for example a permissions error or a bad git remote in
`/opt/pocketbase/<name>`).

---

## Updated, but still on the old version

- Confirm what's running: `/opt/locket/locket --version`, or the version pill in
  the dashboard header. `systemctl status locket` should show a fresh Main PID.
- **Update now** (the banner button) writes the updater's output to
  `/opt/locket/update.log`; also check `journalctl -u locket -n 50 --no-pager`.
- Manual fallback: `bash /opt/locket/scripts/update.sh` (add `--version 0.6.5`
  to pin). On builds older than v0.5.1 the service wasn't restarted after an
  update — run `sudo systemctl restart locket` once.
- Updates preserve your access key, config path, listen address, PocketBase
  home and install dir.

---

## Non-default paths

Every installer flag also works as an environment variable
(`--config`/`CONFIG`, `--pbhome`/`PB_HOME`, `--addr`/`ADDR`, `--domain`/`DOMAIN`,
`--token`/`TOKEN`, `--version`/`VERSION`; `INSTALL_DIR` and `PB_HOME` env for the
rest). Re-running the installer or `update.sh` keeps the values recorded in the
existing unit — no need to pass them again.

For a custom layout:

- scripts (`add.sh`, `generate.sh`, `deploy.sh`) honour `PB_HOME`;
  `generate.sh` also honours `SYSTEMD_DIR` and `CADDY_DIR`.
- `bash /opt/locket/scripts/uninstall.sh` accepts `INSTALL_DIR`, `SYSTEMD_DIR`,
  `CADDY_DIR` — and finds the Locket Caddy site by the upstream recorded in the
  unit's `--addr` (set `UPSTREAM` if the unit is already gone).

---

## Still stuck?

Run `/opt/locket/locket check`, note the ✗ lines, and open an issue at
[github.com/atensaiadmin/locket/issues](https://github.com/atensaiadmin/locket/issues)
with that output (redact hostnames/keys as needed).

See also: [Quick start](quickstart.md) · [Features](features.md) · [Overview](overview.md)
