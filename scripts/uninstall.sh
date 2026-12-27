#!/usr/bin/env bash
# Remove Locket from a server: systemd service, binary, and Caddy site.
#
#   bash uninstall.sh                    # remove everything Locket installed
#
# What it removes:
#   - /etc/systemd/system/locket.service  (the background service)
#   - /opt/locket/                        (the binary + anything Locket added)
#   - the Locket site block from /etc/caddy/Caddyfile (if one was added)
#
# What it does NOT touch (by design):
#   - /opt/pocketbase/                    (your PocketBase instances — untouched!)
#   - other Caddy sites (a .bak of the Caddyfile is kept just in case)
#
# Non-default installs: the same env vars install.sh honours are accepted, e.g.
#   INSTALL_DIR=/srv/locket SYSTEMD_DIR=/etc/systemd/system CADDY_DIR=/etc/caddy bash uninstall.sh
# The Caddy site is found by the loopback upstream recorded in the unit's --addr
# (override with UPSTREAM=127.0.0.1:8090 if the unit is already gone).
set -euo pipefail

INSTALL_DIR="${INSTALL_DIR:-/opt/locket}"
SYSTEMD_DIR="${SYSTEMD_DIR:-/etc/systemd/system}"
CADDY_DIR="${CADDY_DIR:-/etc/caddy}"
SERVICE="$SYSTEMD_DIR/locket.service"
CADDYFILE="$CADDY_DIR/Caddyfile"

if [ -z "${UPSTREAM:-}" ]; then
  ADDR="$(sed -n 's/^ExecStart=.*--addr \([^ ]*\).*/\1/p' "$SERVICE" 2>/dev/null | head -1)"
  ADDR="${ADDR:-:8090}"
  case "$ADDR" in
    :*)        UPSTREAM="127.0.0.1${ADDR}" ;;
    0.0.0.0:*) UPSTREAM="127.0.0.1:${ADDR#0.0.0.0:}" ;;
    *)         UPSTREAM="$ADDR" ;;
  esac
fi

echo "==> Stopping and disabling the service"
if systemctl list-unit-files 2>/dev/null | grep -q '^locket.service'; then
  systemctl stop locket 2>/dev/null || true
  systemctl disable locket 2>/dev/null || true
  rm -f "$SERVICE"
  systemctl daemon-reload
  echo "    removed $SERVICE"
else
  echo "    no locket service found — skipping"
fi

echo "==> Removing install directory"
if [ -d "$INSTALL_DIR" ]; then
  rm -rf "$INSTALL_DIR"
  echo "    removed $INSTALL_DIR"
else
  echo "    nothing to remove"
fi

echo "==> Removing Caddy site (if any)"
if [ -f "$CADDYFILE" ] && grep -q "$UPSTREAM" "$CADDYFILE"; then
  cp "$CADDYFILE" "$CADDYFILE.bak"
  # Drop the site block that proxies to Locket's upstream; keep every other site.
  awk -v upstream="$UPSTREAM" '
    /^[A-Za-z0-9.-]+[[:space:]]*\{/ { in_block=1; block=""; drop=0 }
    in_block {
      block = block $0 "\n"
      if (index($0, "reverse_proxy") && index($0, upstream)) { drop=1 }
    }
    /^[[:space:]]*\}/ { if (in_block) { if (!drop) printf "%s", block; in_block=0; drop=0 }; next }
    !in_block { print }
  ' "$CADDYFILE" > "$CADDYFILE.tmp" && mv "$CADDYFILE.tmp" "$CADDYFILE"
  systemctl reload caddy 2>/dev/null || true
  echo "    removed the Locket site (upstream $UPSTREAM) from $CADDYFILE (backup at $CADDYFILE.bak)"
else
  echo "    no locket entry in $CADDYFILE — skipping"
fi

echo ""
echo "Done. Locket has been uninstalled."
echo "Your PocketBase instances in /opt/pocketbase were NOT touched."
