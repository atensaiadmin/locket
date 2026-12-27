#!/usr/bin/env bash
# Install / update Locket on a server running PocketBase.
# Downloads the latest release binary, installs it to /opt/locket, creates a
# systemd service, and (optionally) wires it into Caddy so it's reachable from
# the web. Must run as root.
#
# One-liner (on the server):
#   curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh | sudo bash
#   curl -fsSL .../install.sh | sudo bash -s -- --domain locket.example.com
#
# Or from a release zip / this repo:
#   sudo bash install.sh
#   sudo bash install.sh --domain locket.example.com --token mysecret
set -euo pipefail

# ---- config (environment variables, then flags override) -------------------
VERSION="${VERSION:-latest}"
DOMAIN="${DOMAIN:-}"
ADDR="${ADDR:-}"
CONFIG="${CONFIG:-}"
PB_HOME="${PB_HOME:-}"
TOKEN="${TOKEN:-}"
INSTALL_DIR="${INSTALL_DIR:-}"
SYSTEMD_DIR="${SYSTEMD_DIR:-/etc/systemd/system}"   # overridable for testing
CADDY_DIR="${CADDY_DIR:-/etc/caddy}"

usage() {
  cat <<'USAGE'
Usage: install.sh [flags]

  --domain X    public hostname for the dashboard; adds a Caddy site with auto-HTTPS
  --token X     access key to pre-configure (auto-generated when publicly exposed)
  --addr X      listen address (default: 127.0.0.1:8090 — loopback only)
  --config X    path to projects.conf (default: /opt/pocketbase/projects.conf)
  --pbhome X    PocketBase home dir (default: the directory of projects.conf)
  --version X   release to install (default: latest)   [env: VERSION]
  -h, --help    show this help

Each flag can also be given as an environment variable, e.g.:
  sudo DOMAIN=locket.example.com bash install.sh
USAGE
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version) [ $# -ge 2 ] || { echo "ERROR: --version needs a value" >&2; exit 2; }; VERSION="$2"; shift 2 ;;
    --domain)  [ $# -ge 2 ] || { echo "ERROR: --domain needs a value" >&2; exit 2; };  DOMAIN="$2";  shift 2 ;;
    --token)   [ $# -ge 2 ] || { echo "ERROR: --token needs a value" >&2; exit 2; };   TOKEN="$2";   shift 2 ;;
    --addr)    [ $# -ge 2 ] || { echo "ERROR: --addr needs a value" >&2; exit 2; };    ADDR="$2";    shift 2 ;;
    --config)  [ $# -ge 2 ] || { echo "ERROR: --config needs a value" >&2; exit 2; };  CONFIG="$2";  shift 2 ;;
    --pbhome)  [ $# -ge 2 ] || { echo "ERROR: --pbhome needs a value" >&2; exit 2; };  PB_HOME="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "ERROR: unknown option '$1' (try --help)" >&2; exit 2 ;;
  esac
done

# ---- must be root -----------------------------------------------------------
if [ "$(id -u)" -ne 0 ]; then
  echo "ERROR: install.sh must be run as root (it writes /opt, /etc/systemd and /etc/caddy)." >&2
  echo "Try:  curl -fsSL https://raw.githubusercontent.com/atensaiadmin/locket/main/scripts/install.sh | sudo bash" >&2
  exit 1
fi

# ---- preflight ---------------------------------------------------------------
for c in curl unzip systemctl; do
  if ! command -v "$c" >/dev/null 2>&1; then
    echo "ERROR: '$c' is required but not installed. Install it first, e.g.  apt-get update && apt-get install -y $c" >&2
    exit 1
  fi
done
if [ ! -d /run/systemd/system ]; then
  echo "WARN: systemd does not appear to be the running init system — the service setup below may fail." >&2
fi

UNIT="$SYSTEMD_DIR/locket.service"

# Re-running the installer (or running update.sh) keeps the existing install's
# settings — config path, listen address, PocketBase home and access key —
# unless a flag or env var explicitly overrides them.
if [ -f "$UNIT" ]; then
  EXEC="$(sed -n 's/^ExecStart=//p' "$UNIT" | head -1)"
  [ -n "$CONFIG" ]  || CONFIG="$(printf '%s\n' "$EXEC" | sed -n 's/.*--config \([^ ]*\).*/\1/p')"
  [ -n "$ADDR" ]    || ADDR="$(printf '%s\n' "$EXEC" | sed -n 's/.*--addr \([^ ]*\).*/\1/p')"
  [ -n "$PB_HOME" ] || PB_HOME="$(printf '%s\n' "$EXEC" | sed -n 's/.*--pbhome \([^ ]*\).*/\1/p')"
  if [ -z "$INSTALL_DIR" ]; then
    EXISTING_BIN="$(printf '%s\n' "$EXEC" | sed -n 's/^\([^ ]*\/locket\).*/\1/p')"
    [ -n "$EXISTING_BIN" ] && INSTALL_DIR="$(dirname "$EXISTING_BIN")"
  fi
  if [ -z "$TOKEN" ]; then
    EXISTING="$(sed -n 's/^Environment=LOCKET_TOKEN=//p' "$UNIT" | head -1)"
    if [ -n "$EXISTING" ]; then
      TOKEN="$EXISTING"
      echo "==> Preserving existing LOCKET_TOKEN"
    fi
  fi
fi

CONFIG="${CONFIG:-/opt/pocketbase/projects.conf}"
PB_HOME="${PB_HOME:-$(dirname "$CONFIG")}"
ADDR="${ADDR:-127.0.0.1:8090}"   # loopback only; Caddy fronts it when DOMAIN is set
INSTALL_DIR="${INSTALL_DIR:-/opt/locket}"

# ---- access key -------------------------------------------------------------
# Generate one when Locket will be reachable from outside loopback (a public
# DOMAIN via Caddy, or an ADDR that binds all interfaces) so the dashboard is
# never open to a first visitor. Loopback-only installs stay in "set your
# access key on first visit" mode — the same flow as PocketBase's first admin.
EXPOSED=0
if [ -n "$DOMAIN" ]; then EXPOSED=1; fi
case "$ADDR" in :*|0.0.0.0:*|\[::\]:*) EXPOSED=1 ;; esac
GENERATED_TOKEN=""
if [ -z "$TOKEN" ] && [ "$EXPOSED" = 1 ]; then
  TOKEN="$(head -c 24 /dev/urandom | base64 | tr -d '+/=' | head -c 32)"
  GENERATED_TOKEN="$TOKEN"
  echo "==> No TOKEN given and Locket will be publicly reachable — generated one:"
  echo "    LOCKET_TOKEN=$TOKEN   (save this!)"
fi

mkdir -p "$INSTALL_DIR"
if [ -n "$GENERATED_TOKEN" ]; then
  printf '%s\n' "$GENERATED_TOKEN" > "$INSTALL_DIR/access-key.txt"
  chmod 600 "$INSTALL_DIR/access-key.txt"
  echo "    (also saved to $INSTALL_DIR/access-key.txt)"
fi

if [ ! -f "$CONFIG" ]; then
  echo "WARN: $CONFIG not found — Locket will start but list no instances until you create it." >&2
  echo "      Fresh server? Run  $INSTALL_DIR/locket init  to set up PocketBase + a starter config there." >&2
  echo "      Or create it yourself — one line per PocketBase instance:  <name> <port> <domain>   (domain is optional)" >&2
fi

REPO="atensaiadmin/locket"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64)  ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) echo "Unsupported arch: $ARCH"; exit 1 ;;
esac

# ---- resolve version ------------------------------------------------------
if [ "$VERSION" = "latest" ]; then
  echo "==> Resolving latest release"
  VERSION="$(curl -s "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name": *"v\([0-9.]*\)".*/\1/p' | head -1)"
  [ -n "$VERSION" ] || { echo "Could not resolve latest version"; exit 1; }
fi
echo "    version: v$VERSION (linux/$ARCH)"

# ---- download + install binary --------------------------------------------
cd "$INSTALL_DIR"

ZIP="locket_${VERSION}_linux_${ARCH}.zip"
echo "==> Downloading $ZIP"
curl -sL -o "$ZIP" "https://github.com/${REPO}/releases/download/v${VERSION}/${ZIP}"
unzip -o "$ZIP" -d "_tmp_$VERSION"

# The release zip may contain the binary at the root OR inside a folder
# (e.g. locket_0.2.0_linux_amd64/locket). Find it either way:
BIN="$(find "_tmp_$VERSION" -type f \( -name locket -o -name locket.exe \) | head -1)"
[ -n "$BIN" ] || { echo "ERROR: locket binary not found in the release zip"; exit 1; }

mv "$BIN" ./locket
chmod +x ./locket

echo "==> Installed: $INSTALL_DIR/locket"
"$INSTALL_DIR/locket" --version 2>/dev/null || true

# ---- deploy the bundled scripts (version-matched, from this release) -------
# Provisioning scripts (add.sh / generate.sh / deploy.sh) go to PB_SCRIPTS so
# the running server uses them.
#
# The installer scripts (install.sh / update.sh / uninstall.sh) are ALSO copied
# to $INSTALL_DIR/scripts so FUTURE updates run the latest installer. Without
# this, a stale copy of update.sh left on the server from an older release keeps
# running the old (no-restart) installer — which is why updates previously
# "downloaded the new binary but never restarted the service".
# Prefer the scripts bundled in the release zip (version-matched); fall back to
# raw.githubusercontent.com in case an older zip lacks them.
PB_SCRIPTS="$PB_HOME/scripts"
mkdir -p "$PB_SCRIPTS" "$INSTALL_DIR/scripts"
# The release zip wraps everything in a folder (locket_<v>_<os>_<arch>/), so the
# bundled scripts live BELOW the extraction root. Resolve them recursively (the
# same way the binary is found above) — a root-relative `[ -f "_tmp_$VERSION/$s" ]`
# check missed the wrapped files, fell back to raw.githubusercontent.com, and got
# HTTP 429 (rate-limited), which silently left add.sh / generate.sh / deploy.sh
# uninstalled → "New Project / Deploy may not work".
for s in add.sh generate.sh deploy.sh; do
  if SRC="$(find "_tmp_$VERSION" -type f -name "$s" -print -quit)" && [ -n "$SRC" ]; then
    install -m 755 "$SRC" "$PB_SCRIPTS/$s"
    echo "  installed provisioning script: $s (from release)"
  elif curl -fsSL -o "$PB_SCRIPTS/$s" "https://raw.githubusercontent.com/$REPO/main/scripts/$s"; then
    chmod +x "$PB_SCRIPTS/$s"
    echo "  installed provisioning script: $s (from GitHub)"
  else
    echo "  WARN: could not fetch $s — New Project / Deploy may not work"
  fi
done
for s in install.sh update.sh uninstall.sh; do
  if SRC="$(find "_tmp_$VERSION" -type f -name "$s" -print -quit)" && [ -n "$SRC" ]; then
    install -m 755 "$SRC" "$INSTALL_DIR/scripts/$s"
    echo "  installed installer script: $s (from release)"
  elif curl -fsSL -o "$INSTALL_DIR/scripts/$s" "https://raw.githubusercontent.com/$REPO/main/scripts/$s"; then
    chmod +x "$INSTALL_DIR/scripts/$s"
    echo "  installed installer script: $s (from GitHub)"
  else
    echo "  WARN: could not fetch $s — future updates won't auto-restart"
  fi
done

rm -rf "_tmp_$VERSION" "$ZIP"

# ---- systemd service ------------------------------------------------------
echo "==> Creating systemd service"
ENV_LINES=""
if [ -n "$TOKEN" ]; then
  ENV_LINES="Environment=LOCKET_TOKEN=$TOKEN"
fi
cat > "$UNIT" <<EOF
[Unit]
Description=Locket — PocketBase control plane
After=network.target

[Service]
Type=simple
ExecStart=$INSTALL_DIR/locket --config $CONFIG --pbhome $PB_HOME --addr $ADDR --install-dir $INSTALL_DIR
$ENV_LINES
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable locket
# Always (re)start so a freshly installed binary is actually loaded.
# NOTE: `enable --now` alone does NOT restart an already-running service, which
# previously caused updates to silently keep the old process running.
systemctl restart locket
systemctl status locket --no-pager | head -8 || true

# ---- optional: Caddy reverse proxy ----------------------------------------
if [ -n "$DOMAIN" ]; then
  # Caddy proxies to this host's loopback port, whatever form ADDR took.
  case "$ADDR" in
    :*)        UPSTREAM="127.0.0.1${ADDR}" ;;
    0.0.0.0:*) UPSTREAM="127.0.0.1:${ADDR#0.0.0.0:}" ;;
    *)         UPSTREAM="$ADDR" ;;
  esac
  mkdir -p "$CADDY_DIR"
  ESC_DOMAIN="${DOMAIN//./\\.}"
  if grep -qE "^[[:space:]]*${ESC_DOMAIN}[[:space:]]*\{" "$CADDY_DIR/Caddyfile" 2>/dev/null; then
    echo "==> Caddy site for $DOMAIN already present — leaving it as is"
  else
    echo "==> Adding Caddy site for $DOMAIN (upstream $UPSTREAM)"
    cat >> "$CADDY_DIR/Caddyfile" <<EOF

$DOMAIN {
	reverse_proxy $UPSTREAM
}
EOF
  fi
  systemctl reload caddy 2>/dev/null || echo "    (caddy not running — reload skipped)"
  echo "    Remember: point $DOMAIN -> this server in DNS (A record, DNS-only/grey cloud)."
fi

# ---- verify + next steps ----------------------------------------------------
LOCAL_PORT="${ADDR##*:}"
LOCAL_URL="http://127.0.0.1:${LOCAL_PORT}"
if curl -fsS -o /dev/null --max-time 3 "$LOCAL_URL/api/health" 2>/dev/null; then
  echo "==> Health check: Locket is responding at $LOCAL_URL"
else
  echo "WARN: Locket did not answer at $LOCAL_URL yet. Check:  journalctl -u locket -n 50 --no-pager" >&2
fi

echo ""
echo "==> Checking the install"
"$INSTALL_DIR/locket" check --config "$CONFIG" --pbhome "$PB_HOME" --health=false || true

echo ""
echo "============================================================================"
echo " Locket is installed"
echo "============================================================================"
case "$ADDR" in
  127.0.0.1:*|localhost:*|\[::1\]:*) BOUND_LOOPBACK=1 ;;
  *) BOUND_LOOPBACK=0 ;;
esac
if [ -n "$DOMAIN" ]; then
  echo "  Dashboard:   https://$DOMAIN"
elif [ "$BOUND_LOOPBACK" = 1 ]; then
  echo "  Dashboard:   $LOCAL_URL  (loopback only — not reachable from the internet)"
  echo "  From a laptop, tunnel in first:"
  echo "      ssh -L ${LOCAL_PORT}:127.0.0.1:${LOCAL_PORT} root@<this-server>"
  echo "      then open http://127.0.0.1:${LOCAL_PORT}"
else
  echo "  Dashboard:   http://<this-server>:${LOCAL_PORT}  (bound on all interfaces — put a domain + HTTPS in front)"
fi
if [ -n "$TOKEN" ]; then
  if [ -n "$GENERATED_TOKEN" ]; then
    echo "  Access key:  the generated LOCKET_TOKEN printed above (also in $INSTALL_DIR/access-key.txt)"
  else
    echo "  Access key:  the configured TOKEN (passed at install or preserved from the existing unit)"
  fi
else
  echo "  Access key:  none yet — the first visit asks you to create one"
fi
echo "  Config:      $CONFIG   (one line per instance: <name> <port> <domain>)"
echo "  Diagnostics: $INSTALL_DIR/locket check --config $CONFIG --pbhome $PB_HOME"
echo "  Update:      bash $INSTALL_DIR/scripts/update.sh"
echo "  Docs:        https://atensaiadmin.github.io/locket/quickstart/"
