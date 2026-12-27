#!/usr/bin/env bash
# Update Locket to the latest (or a specific) release.
# This is a thin, friendlier wrapper around install.sh — which already handles
# replacing the binary, rewriting the systemd unit, and restarting.
#
#   bash update.sh                    # update to the latest release
#   bash update.sh --version 0.5.4    # update to a specific version
#
# Existing settings (config path, listen address, PocketBase home, access key)
# are preserved by install.sh — no need to pass them again.
set -euo pipefail
cd "$(dirname "$0")"

VERSION="${VERSION:-latest}"

echo "==> Updating Locket"
echo "    target: $VERSION"

# install.sh is idempotent: re-running it replaces the binary + restarts.
DOMAIN="${DOMAIN:-}" bash install.sh "$@" | sed 's/^/    /'

echo ""
echo "Update complete."
echo "Verify:  curl -s http://127.0.0.1:8090/api/version"
