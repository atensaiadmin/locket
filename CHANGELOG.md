# Changelog

All notable changes to Locket. Format based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Versioning follows [Semantic Versioning](https://semver.org/).

## [0.7.4] — 2026-12-27

**PocketBase binary upgrades — official release, canary instance, automatic rollback.**

### Added
- **Update detection** — `GET /api/pocketbase/version` compares the installed
  binary (`pocketbase --version`) with the latest official PocketBase release
  (GitHub releases API, cached 30 min). When newer, the dashboard shows a
  banner: *PocketBase vX is available — your instances run vY* with **Upgrade…**
  and a release-notes link.
- **Upgrade dialog** with a live log, driven by
  `POST /api/pocketbase/upgrade` (`{"version":"0.40.6"}`, empty = latest) and
  `GET /api/pocketbase/upgrade` (job status + log, polled by the UI). One job at
  a time; version format validated; refuses the already-installed version.
- **Upgrade orchestration** (`runPBUpgrade`):
  1. download the **official** PocketBase release zip and verify the binary
     reports the target version (`--version`) — abort before touching anything
     if not
  2. take a **pre-upgrade backup** of every responding instance through
     PocketBase's own backup API (best effort — unreachable instances are noted)
  3. stop every systemd unit and wait for the ports to close
  4. swap the shared binary — previous kept as `<pbhome>/pocketbase.prev`
  5. **canary**: start one instance first and wait for `/api/health`
  6. start the rest and wait until every instance is healthy
  7. on any failure (start error, canary or later instance unhealthy): stop all,
     put `pocketbase.prev` back, restart everything and re-check health —
     automatic rollback, nothing lost
- Demo mode reports no PocketBase update (never phones home).
- Tests: success order (all stopped → canary started first → rest), canary
  failure → rollback, later-instance failure → rollback, download failure /
  wrong binary version leave the binary untouched, handler validation
  (invalid/same version, conflict while running, demo), version-info edges.

### Changed
- Docs: Quick start "Upgrading PocketBase" section, Features/README bullets,
  upgrade-log screenshot; `waitHealthy` is now a package var (tests).
- `locket` now caches the latest PocketBase release lookup for 30 minutes.

## [0.7.3] — 2026-12-27

**Real backups — PocketBase's own backup system, from the dashboard.**

### Added
- **Backups modal** (per-instance *Backups* button on every card):
  - **Backup now** — creates a backup through PocketBase's official backup API
    (`POST /api/backups`); the archive is PocketBase's own consistent snapshot
    in `<pbhome>/<name>/data/backups/`. Locket never tars a live `data.db`.
  - **Scheduled backups + retention** — presets (Hourly, Every 6h, Daily 03:00,
    Weekly) or a custom 5-field cron plus *Keep last*; saved into PocketBase's
    own backups settings (`PATCH /api/settings` → `backups.cron` /
    `backups.cronMaxKeep`), so PocketBase runs the schedule itself.
  - **List / download / restore** — archives with size and age; download streams
    the zip through Locket's auth (PocketBase file token under the hood);
    restore asks for confirmation, then shows a live restore log.
- **Restore with safety net** — `POST /api/instances/<name>/backups/<key>/restore`:
  takes a safety backup of the current state through PocketBase's API, stops the
  systemd unit, unpacks the archive into the stopped data dir (refusing path
  traversal / archives without `data.db`), clears stale SQLite WAL/SHM files
  that would otherwise be replayed over the restored database, starts the unit
  and waits for a healthy `/api/health` — rolling back to the previous files
  automatically if the instance doesn't come up. The previous files are kept in
  `<pbhome>/<name>/.pre-restore-<ts>/` and as the safety backup for undo.
- **Locket backup account** — per instance, `locket-backup@<name>.local`, created
  on first use with the official `pocketbase superuser upsert` CLI; the random
  password lives root-only (0600) in `<pbhome>/<name>/.locket-backup.json`.
- **API**: `GET/POST /api/instances/<name>/backups`,
  `PUT …/backups/schedule`, `GET …/backups/<key>/download`,
  `POST …/backups/<key>/restore` (auth required, key validated).
- **Ops card** now counts PocketBase's own backup archives
  (`<pbhome>/<name>/data/backups/*.zip`), falling back to legacy
  `/var/backups/pocketbase/<name>_*.tar.gz` tarballs.
- Demo mode shows a seeded backups list (writes disabled).
- Tests: backup key validation, PB timestamp normalisation, archive inspection
  (path traversal / missing `data.db` refused), restore orchestration incl.
  rollback when unhealthy, schedule validation, demo routing.

### Fixed
- **First-boot race in the New Project wizard** — after `add.sh` starts a brand
  new instance, Locket now waits until `/api/health` is green before running
  `pocketbase superuser upsert`. Previously both processes could initialise the
  fresh SQLite file at the same time (`SQLITE_BUSY`), crashing the first start.

### Changed
- Docs: Quick start "Backups" section, Features/README bullets, backups modal
  screenshot.

## [0.7.2] — 2026-12-27

**Starter schemas — pick a blueprint in the wizard, collections exist on first boot.**

### Added
- **Three starter blueprints**, shipped as plain PocketBase migration files
  (`pb_migrations/*.js`, generated by PocketBase v0.40.6 and verified to apply
  on v0.40.6 and v0.39.10) plus a `schema.json` describing them:
  - **Waitlist** — `waitlist` collection: public create rule (`""`) so anyone
    can join, superuser-only reads; unique index on `email`; `status` select
    (waiting / invited / joined); `name`, `source`, `notes`.
  - **Notes** — `notes` collection: `title`, rich-text `content`, `tags`
    select, `pinned` bool; superuser only.
  - **SaaS base** — the built-in `users` auth collection gets sign-up, then
    `organizations` (owner relation) and `projects` (organization relation,
    cascade delete) with owner-scoped API rules
    (`@request.auth.id != "" && organization.owner = @request.auth.id`).
    Verified: a second user cannot create, list, read or patch another user's
    organization/projects; guests see nothing.
- **Starter picker in the New Project wizard** — Blank (default) + the
  blueprints above with a one-line description and their collection names.
  `GET /api/schemas` lists them (embedded in the binary, plus any custom
  folder an admin adds to `<pbhome>/schema-templates/`).
- **`POST /api/projects` takes `template`** — validated against the known
  blueprints (unknown → 400 listing the available ones), passed as the 4th
  argument to `add.sh`, and echoed back in the response as `schema`; the
  connect card shows the starter and its collections.
- **`add.sh <name> <port> [domain] [starter]`** — copies
  `<pbhome>/schema-templates/<starter>/*.js` into the new instance's
  `pb_migrations/`; PocketBase applies them itself on first start.
- **`locket init`** now writes the blueprints to
  `<pbhome>/schema-templates/{notes,saas,waitlist}/` (and reports them).
- Tests for the embedded blueprints, materialization, `GET /api/schemas`. 

### Changed
- Docs: Quick start step 5 (starter table), Features and README bullets;
  refreshed New Project screenshot + connect card with starter schema.

## [0.7.1] — 2026-12-27

**New Project wizard — DNS pre-check, superuser creation, connect card.**

### Added
- **DNS pre-check** — `GET /api/dns-check?domain=…` resolves the domain and
  compares it with this server's public IP (cached, best effort). The New
  Project modal has a **Check DNS** button that reports "points to this server",
  "resolves elsewhere" (with both addresses) or "doesn't resolve yet". It is
  informational only and never blocks creation.
- **Superuser in the wizard** — optional email + password fields. After
  `add.sh` succeeds Locket runs the official
  `pocketbase superuser upsert <email> <password> --dir=<pbhome>/<name>/data`
  CLI (as the `pocketbase` user when running as root). A blank password
  generates a 20-character random password that is returned **once** and never
  stored by Locket. `POST /api/projects` now also returns `instance` and
  `superuser` objects; if the upsert fails the error says the instance is
  running and prints the retry command.
- **Connect card** — after a successful create the dashboard shows the new
  instance's Admin UI link, API base URL and health endpoint, the superuser
  email (plus the generated password, flagged shown-once) and a copy-ready
  JavaScript SDK snippet, each with a copy button. Dismissible.
- **Per-instance `PB_ENCRYPT_KEY`** — new instances get their own random key
  instead of the shared `CHANGE_ME…` placeholder; it is also saved to
  `<pbhome>/<name>/.pb_encrypt_key` (mode 600). `generate.sh` keeps the key an
  existing unit already has — it never rotates a key that may have encrypted
  data — and prints a note while an old placeholder is still in place.
- Tests for superuser validation, password generation and the DNS-check
  endpoint.

### Changed
- `generate.sh`: unit template comment + per-instance key handling above.
- Docs: Quick start step 5 rewritten for the wizard; Features/README list the
  wizard, per-instance secrets and connect card; refreshed New Project
  screenshot and new connect-card screenshot.

## [0.7.0] — 2026-12-27

**`locket init` — bootstrap a PocketBase home on a bare server.**

### Added
- **`locket init [--pbhome DIR] [--config PATH] [--pocketbase-version latest|keep|X.Y.Z] [--dry-run]`**
  — creates what Locket's provisioning expects on a fresh server:
  - the **official PocketBase release binary**, downloaded from GitHub
    (latest or a pinned version) and verified by running `--version`
  - a starter `projects.conf` (comment-only — valid empty fleet)
  - `project-template/{pb_hooks,pb_migrations,pb_public}` (the scaffold copied
    into each new instance)
  - the `pocketbase` system user (Linux, as root) and `/var/backups/pocketbase`
  - checks for Caddy / systemd / provisioning scripts
  Idempotent; `--dry-run` prints the plan without changing anything.
- `projects.conf` with zero entries is no longer an error: the dashboard shows
  its guided empty state, and `locket check` notes "none yet".
- `locket check` suggests `locket init` when the config file is missing.
- Docs: "How Locket treats PocketBase" boundary note (companion, not fork;
  official CLI/API/env/migrations only) + README / Quick start / landing
  mention `locket init`.

### Changed
- `install.sh` now hints at `locket init` when `projects.conf` is absent.

## [0.6.10] — 2026-12-27

### Fixed
- **Installer summary no longer claims "loopback only" when the address binds
  all interfaces** — when `--addr` is `:8090` (or another public bind, e.g.
  preserved from an older unit), the next-steps block now says "bound on all
  interfaces — put a domain + HTTPS in front" instead of suggesting an SSH
  tunnel. Loopback binds keep the tunnel instructions.

## [0.6.9] — 2026-12-27

### Fixed
- **PocketBase version shown correctly** — `pocketbase --version` prints
  `pocketbase version 0.39.10`, which the dashboard (which prepends `v`) and
  `locket check` rendered as `vpocketbase version 0.39.10`. The version is now
  normalised to `0.39.10` (dashboard: `v0.39.10`).
- **`locket check` recognises a key configured in the systemd unit** — it
  reported "access key: not set yet" when `LOCKET_TOKEN` lived in
  `locket.service` (or a drop-in), because the CLI doesn't inherit the
  service's environment. It now reports "set via LOCKET_TOKEN in the systemd
  unit".

## [0.6.8] — 2026-12-27

**CI: vet, tests, build and docs checks on every push / pull request.**

### Added
- `.github/workflows/ci.yml` — Go job (`go vet ./...`, `go test ./...`), web job
  (`npm ci`, `npm run build`) and a docs/scripts job (`mkdocs build --strict`
  plus `bash -n scripts/*.sh`); runs on pushes to `main` and on pull requests.
- `server/static/.gitkeep` so the Go embed pattern resolves on a fresh checkout
  and `go vet` / `go test` work before the web build.
- README: CI badge now points at the CI workflow, plus a short Development
  section (tests, build script, `--demo`).

### Changed
- `.gitignore`: ignore `server/static/*` with a `.gitkeep` exception.

## [0.6.7] — 2026-12-27

**Docs: fresh screenshots across the dashboard docs.**

### Changed
- Refreshed the hero / README dashboard screenshot (current UI: checked
  timestamp, Docs + Settings, demo badge, a down instance with its reason and
  history dips).
- New screenshots in `docs/assets/screenshots/` — logs drawer, New Project
  modal (optional domain + suggested port), update banner (`Update now`), and
  Settings — embedded in the Quick start and Features pages.

## [0.6.6] — 2026-12-27

**Demo mode: try the dashboard without PocketBase or systemd.**

### Added
- `locket --demo` serves a seeded sample fleet — three instances (one with a
  simulated outage), fake ops numbers, seeded health-history sparklines, sample
  `journalctl`-style logs (with level filtering) and simulated deploy/restart
  output. Read-only showcase on loopback (`127.0.0.1:8090`), no access key.
- Demo mode never phones home for the update check; New Project, Update and
  change-key are refused with clear messages; the dashboard labels itself
  ("demo — sample data") in the header and Settings.
- Tests for demo data (rows, history, log level filter, simulated actions,
  auth bypass).
- Landing, README, Features and Quick start mention `./locket --demo`.

## [0.6.5] — 2026-12-27

**Docs: troubleshooting FAQ, requirements summary, consistent links.**

### Added
- **[Troubleshooting](https://atensaiadmin.github.io/locket/troubleshooting/)**
  page: forgotten access key (recover from the unit / key file / browser, or
  reset with a `LOCKET_TOKEN` drop-in), "Couldn't load your instances",
  instances showing down, logs off-systemd, Caddy/HTTPS (DNS, 525), busy ports,
  New Project / Deploy failures, "updated but still old version", non-default
  paths, and a requirements-at-a-glance table.
- Troubleshooting card on the landing page, entry in the docs nav, README link,
  and a pointer at the end of the Quick start.

### Changed
- README, landing and Quick start use the same install commands, flag/env
  table and requirements wording (no functional changes).

## [0.6.4] — 2026-12-27

**Non-default layouts: PB_HOME, install dir and Caddy upstream are honoured everywhere.**

### Changed
- `deploy.sh` honours `PB_HOME` (like `add.sh` / `generate.sh` already do).
- The systemd unit now passes `--install-dir`, so Settings and the Update
  button find the real install directory; re-running `install.sh` also
  preserves a custom `INSTALL_DIR` discovered in the existing unit.
- `uninstall.sh` accepts `INSTALL_DIR`, `SYSTEMD_DIR` and `CADDY_DIR`
  overrides and removes the Locket Caddy site by the loopback upstream recorded
  in the unit's `--addr` (default `127.0.0.1:8090`), keeping every other site.
  Set `UPSTREAM` if the unit is already gone.

### Fixed
- A PocketBase home outside `/opt/pocketbase` or a Locket install outside
  `/opt/locket` no longer breaks Deploy/Restart provisioning lookups, leaves a
  stale Caddy site on uninstall, or points the updater at the wrong directory.

## [0.6.3] — 2026-12-27

**Settings panel + change access key from the dashboard.**

### Added
- **Settings** in the dashboard header: change your access key (verifies the
  current key, stores the new one hashed and switches this browser over), see
  the running version and server paths (config, PocketBase home, install dir),
  copy the terminal update command, and jump to docs / releases / GitHub.
- `GET /api/settings` returns those read-only server details;
  `POST /api/auth/change-key` changes the key.
- Changing the key is refused with a clear explanation when it is managed by
  the `LOCKET_TOKEN` environment variable (edit the systemd unit instead).
- Login / setup form inputs carry autocomplete hints for password managers.
- Tests for change-key (wrong current key, short key, env-managed) and the
  settings endpoint.

### Changed
- Quick start, Features and README mention Settings / changing the access key.

## [0.6.2] — 2026-12-27

**One-click update from the dashboard.**

### Added
- **Update now button** — the "new version available" banner now starts the
  server-side updater directly (`POST /api/update`, auth required) instead of
  only linking to GitHub Releases.
  - The updater (`/opt/locket/scripts/update.sh`) runs in a transient
    `systemd-run` unit so `install.sh`'s restart doesn't kill it mid-run
    (falls back to `nohup` where systemd-run is unavailable); its output goes
    to `/opt/locket/update.log`.
  - The dashboard reports "Updating…", waits for Locket to answer again and
    reloads the page once the running version changes.
- `locket --install-dir` flag (default `/opt/locket`) locates the updater
  script on non-default installs.
- Tests for the update handler (method check, missing script, starts script).

### Changed
- README, Quick start and Features describe the in-dashboard update button and
  the update log location.

## [0.6.1] — 2026-12-27

**New Project: optional domain and a real free-port suggestion.**

### Added
- **Free-port suggestion** — the New Project modal asks the server for the
  first actually-free port (`GET /api/projects/suggest-port`); creating a
  project on a busy port is rejected with a clear 409 message.
- **Domain is optional in New Project** — leave the domain blank to serve the
  instance on its port only (no Caddy site until a domain is added).
  `add.sh` / `generate.sh` accept `name port` without a domain and skip the
  Caddy site for it; domain-less instances show "no domain" in the dashboard.
- Tests for project-input validation (name / port / optional domain) and
  busy-port detection.

### Changed
- `generate.sh` honours `PB_HOME`, `SYSTEMD_DIR` and `CADDY_DIR` environment
  variables (defaults unchanged) so it can run outside `/opt` and `/etc`.
- Landing, README, Features and Quick start describe the optional domain.

## [0.6.0] — 2026-12-27

**Easier first run: one-line install, diagnostics, live dashboard.**

### Added
- **`locket check`** — a read-only diagnostics command (also run at the end of
  install): validates `projects.conf`, shows the PocketBase binary / systemctl /
  journalctl / Caddy / backups it can see, reports access-key state, and pings
  each instance's `/api/health`. `locket --version` prints the version too.
- **One-line root install** — `curl -fsSL …/scripts/install.sh | sudo bash`
  (optionally `| sudo bash -s -- --domain … --token …`). The installer accepts
  flags (`--domain --token --addr --config --pbhome --version`) and env vars,
  checks `curl`/`unzip`/`systemctl` up front, and prints a next-steps summary.
- Dashboard now refreshes health automatically every 20s while the tab is
  visible (polling also updates the header's `checked HH:MM:SS` timestamp).
- Dashboard shows a short health-failure reason per instance (e.g. "connection
  refused — is PocketBase running?") and full detail on hover.
- Guided empty state and error state that explain the `projects.conf` format,
  using the server's error hint; Docs link in the header.
- `projects.conf` lines may omit the domain (`name port`) for port-only
  instances.

### Changed
- **Loopback by default** — `install.sh` binds `127.0.0.1:8090` unless `--addr`
  is passed; Caddy fronts it when `--domain` is set. An access key is
  auto-generated only when Locket is publicly exposed (printed and saved to
  `/opt/locket/access-key.txt`).
- Re-running the installer / `update.sh` preserves the existing `projects.conf`
  path, listen address, PocketBase home and access key from the unit, and never
  duplicates the Caddy site.
- Card actions show per-card progress ("Restarting…" / "Deploying…") and the
  action output scrolls into view.
- README, landing page and Quick start now document the one-liner and the
  installer flags/env table.

### Fixed
- `projects.conf` parse errors now report the file and line number instead of
  silently skipping malformed lines; `/api/instances` errors include a fix hint.
- Updating with a custom config path or address no longer resets the systemd
  unit to defaults; the unit now passes `--pbhome` so provisioning scripts find
  the right PocketBase home.

## [0.5.4] — 2026-08-17

### Fixed
- **New Project modal now closes on success** — after a project was created the
  modal stayed open with the "Create project" button still active, so clicking
  it again re-submitted and errored with "project already exists". The modal now
  auto-closes, shows the provisioning output in the main output area (so the
  "point DNS" next step isn't lost), and refreshes the fleet list.

## [0.5.3] — 2026-08-17

### Fixed
- **Updates no longer break New Project / Deploy** — `install.sh` looked for the
  release's bundled scripts at the zip root (`_tmp_$VERSION/$s`), but the zip
  wraps everything in `locket_<v>_<os>_<arch>/`, so the check never matched. It
  then fell back to `raw.githubusercontent.com`, which rate-limits (HTTP 429),
  leaving `add.sh` / `generate.sh` / `deploy.sh` uninstalled. Bundled scripts
  are now resolved recursively with `find` (like the binary), so updates install
  version-matched scripts from the zip with no GitHub dependency.

## [0.5.2] — 2026-08-16

### Changed
- **Installer is now self-installing** — `install.sh` copies the latest
  `install.sh` / `update.sh` / `uninstall.sh` to `/opt/locket/scripts/`, so
  future updates always run the newest installer. A stale copy of `update.sh`
  left on the server (from an older release) previously kept running the old
  no-restart installer — that's why updates "downloaded but never restarted".
  Canonical update command is now: `bash /opt/locket/scripts/update.sh`.
- Bundled provisioning scripts are now actually deployed **from the release
  zip** (version-matched) instead of always falling back to GitHub raw — the
  temp extraction dir was being deleted before they were copied.

## [0.5.1] — 2026-08-16

### Fixed
- **Updates now actually take effect** — `install.sh` restarts `locket.service`
  after installing a new binary (`enable --now` alone never restarted an
  already-running service, so the old process kept running in memory after
  `update.sh`). One-time fix for already-updated servers:
  `systemctl restart locket`.
- **Stay logged in across refreshes** — `/api/auth/status` now sends the stored
  access key, so reloading or restarting the page no longer drops you back to
  the login screen.
- **Deploy/Restart output no longer sticks around** — output is cleared when a
  new action starts and can be dismissed with an ✕ button. Failed actions now
  show the script's real output (styled red) instead of a bare "exit status 1".

## [0.5.0] — 2026-08-16

### Changed
- **Logs open in a side drawer** instead of a modal (`LogsDrawer` replaces
  `LogsModal`) — easier to read logs while keeping the fleet table in view.
- Dashboard polish: refreshed fleet table layout and button styling.

## [0.4.1] — 2026-08-14

### Added
- **Self-contained releases** — release zips now bundle the provisioning
  scripts (`add.sh`, `generate.sh`, `deploy.sh`) and the installer scripts
  (`install.sh`, `update.sh`, `uninstall.sh`), so a download installs
  version-matched scripts with no dependency on the live repo.
- Runtime scripts ship in the repo (`scripts/`) and `install.sh` deploys them
  to `/opt/pocketbase/scripts/` automatically (chmod +x).

### Fixed
- **New Project works without Caddy** — `generate.sh` warns instead of failing
  if Caddy isn't running, so the instance is still created and serves on its
  port (just no https subdomain).
- **New Project modal shows the script's real output on failure**, so errors
  are visible in the UI instead of a bare "add.sh failed: exit status 1".

## [0.4.0] — 2026-08-14

### Added
- **New Project button** — create a PocketBase instance straight from the
  dashboard (`＋ New Project`). Enter a name, port and domain; Locket appends it
  to `projects.conf`, scaffolds `/opt/pocketbase/<name>` from the project
  template, regenerates the systemd + Caddy configs, and starts the new service.
  - `POST /api/projects` (auth required) with server-side validation
    (name / port / domain format, duplicate checks against the live config).
  - New `add.sh` provisioning script (ships alongside `deploy.sh`).
  - Port field auto-suggests the next free port.
- The server now passes `PB_HOME` explicitly to provisioning scripts, so the
  script home and `--pbhome` can never drift.

### Fixed
- **Update banner compared versions by string.** It could claim a newer release
  existed when the running build was actually ahead of the latest published
  release (e.g. running v0.4.0 while v0.3.0 was the newest tag). It now compares
  numerically (semver), so it only appears for genuinely newer releases.
- **`install.sh` / `update.sh` no longer reset your access key.** The installer
  now preserves an existing `LOCKET_TOKEN` from the current systemd unit when
  re-run; an explicit `TOKEN=...` still wins.

## [0.3.0] — 2026-08-14

### Added
- **Ops dashboard columns** — per-instance **uptime** (systemd), **disk usage**
  (`du`), and **backup count/last-run** (from `/var/backups/pocketbase`).
- **Status history + sparkline** — Locket passively records health checks and
  shows a rolling 60-observation sparkline per instance (`/api/history/<name>`).
- `ops.go` + `history.go` backends; all values degrade gracefully when not on a
  systemd/PocketBase host (e.g. local dev on macOS).

### Changed
- `GET /api/instances` now includes an `ops` object per instance.

## [0.2.1] — 2026-08-14

### Fixed
- **Logo rendering in production builds.** The logo was referenced as a hardcoded
  path, which Vite doesn't rewrite in built assets — the bundled app showed a
  broken image (and the server build still showed the old padlock emoji). Now
  imported properly (`vite-env.d.ts` added).
- Logo now shows in the header, login/setup screens, and favicon.

## [0.2.0] — 2026-08-14

### Added
- **Access-key auth** — first-run "set your access key" screen (mirrors PocketBase's first-admin flow), login screen, logout. Keys stored hashed (SHA-256, owner-only file).
- **Update checker** — `/api/version` reports the running version + latest release; the dashboard shows an amber "new version available" banner with a link to releases.
- **Bind guard** — Locket refuses to start on a public interface if no access key is configured (prevents an unauthenticated dashboard being exposed).
- `install.sh` supports `TOKEN=...` to pre-configure the key; auto-generates one on public installs.
- `scripts/update.sh` — thin wrapper around `install.sh` for easy updates.
- Proper user-guide docs (`docs/quickstart.md`), rewritten `README.md`.

### Changed
- Version is now baked into the binary at build time via `-ldflags`.

## [0.1.0] — 2026-08-14

### Added
- Fleet dashboard: lists every instance from `projects.conf` with live health.
- Actions: **Deploy** (`deploy.sh <name>`) and **Restart** (`systemctl restart`), whitelisted + validated.
- **Logs viewer** — `journalctl` per instance with level filter and live follow (graceful fallback when not on a systemd host).
- Deep-links into each instance's native admin (`/_/`).
- Single embedded binary (`build.sh`), cross-platform release builds (`release.sh`), automated GitHub Releases.
- One-command install (`scripts/install.sh`), uninstaller (`scripts/uninstall.sh`).
- Dev wiki (private, local-only) + public docs.

[0.2.0]: https://github.com/atensaiadmin/locket/compare/v0.1.0...v0.2.0
[0.3.0]: https://github.com/atensaiadmin/locket/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/atensaiadmin/locket/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/atensaiadmin/locket/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/atensaiadmin/locket/releases/tag/v0.1.0
