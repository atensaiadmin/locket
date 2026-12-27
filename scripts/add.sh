#!/usr/bin/env bash
# Add a new PocketBase project on this server (the "create instance" step).
#
#   add.sh <name> <port> [domain] [starter]
#
#   domain  — optional (leave blank to serve on the port only)
#   starter — optional schema blueprint (waitlist | notes | saas | blank),
#             a folder in $PB_HOME/schema-templates/ whose *.js files are plain
#             PocketBase migrations copied into the new instance's
#             pb_migrations/ (PocketBase applies them itself on first start)
#
# What it does:
#   1. validates the inputs (name / port / optional domain / optional starter)
#   2. appends "<name> <port> <domain>" to projects.conf
#   3. scaffolds /opt/pocketbase/<name> from the project template (+ starter migrations)
#   4. re-runs generate.sh (systemd units + Caddyfile, reloads both)
#   5. enables + starts pocketbase-<name>
#
# After this, point DNS for <domain> at this VPS and open https://<domain>/_/
# to create the PocketBase superuser.
set -euo pipefail

PB_HOME="${PB_HOME:-/opt/pocketbase}"
CONF="$PB_HOME/projects.conf"
TEMPLATE_DIR="$PB_HOME/project-template"

NAME="${1:-}"
PORT="${2:-}"
DOMAIN="${3:-}"
SCHEMA="${4:-}"
SCHEMA_DIR="$PB_HOME/schema-templates"

# ---- validate inputs -------------------------------------------------------
[[ "$NAME" =~ ^[a-z][a-z0-9-]{1,62}$ ]] || {
  echo "ERROR: invalid name '$NAME' — use 2-63 chars: lowercase letters, digits, hyphens (start with a letter)" >&2
  exit 1
}
[[ "$PORT" =~ ^[0-9]+$ ]] && [ "$PORT" -ge 1024 ] && [ "$PORT" -le 65535 ] || {
  echo "ERROR: invalid port '$PORT' — use a number between 1024 and 65535" >&2
  exit 1
}
# Domain is optional — leave it blank to serve the instance on its port only
# (no Caddy site / HTTPS until you add one later).
if [ -n "$DOMAIN" ]; then
  [[ "$DOMAIN" =~ ^([a-z0-9-]+\.)+[a-z]{2,}$ ]] || {
    echo "ERROR: invalid domain '$DOMAIN' — use a hostname like app.example.com (or leave it blank)" >&2
    exit 1
  }
fi

# Starter schema blueprint is optional; "blank" is the same as none.
[ "$SCHEMA" = "blank" ] && SCHEMA=""
if [ -n "$SCHEMA" ]; then
  [[ "$SCHEMA" =~ ^[a-z][a-z0-9-]*$ ]] || {
    echo "ERROR: invalid starter '$SCHEMA' — use a folder name like waitlist, notes or saas" >&2
    exit 1
  }
  if [ ! -d "$SCHEMA_DIR/$SCHEMA" ] || ! compgen -G "$SCHEMA_DIR/$SCHEMA/*.js" > /dev/null; then
    echo "ERROR: unknown starter '$SCHEMA' — available: $(ls "$SCHEMA_DIR" 2>/dev/null | tr '\n' ' ')" >&2
    exit 1
  fi
fi

[ -f "$CONF" ] || { echo "ERROR: missing $CONF" >&2; exit 1; }

# ---- reject duplicates (skip comment lines — mirrors Go's loadProjects) ----
# Field 1 = name, field 2 = port; only non-comment lines count.
if grep -vE '^[[:space:]]*#' "$CONF" | cut -d' ' -f1 | grep -qx -- "$NAME"; then
  echo "ERROR: project '$NAME' already exists in $CONF" >&2
  exit 1
fi
if grep -vE '^[[:space:]]*#' "$CONF" | cut -d' ' -f2 | grep -qx -- "$PORT"; then
  echo "ERROR: port '$PORT' already used in $CONF" >&2
  exit 1
fi

# ---- register in projects.conf --------------------------------------------
if [ -n "$DOMAIN" ]; then
  echo "$NAME $PORT $DOMAIN" >> "$CONF"
else
  echo "$NAME $PORT" >> "$CONF"
fi
echo "==> registered $NAME (${DOMAIN:-no domain} -> :$PORT) in $CONF"

# ---- scaffold the project dir ---------------------------------------------
mkdir -p "$PB_HOME/$NAME"
if [ -d "$TEMPLATE_DIR" ]; then
  cp -r "$TEMPLATE_DIR/." "$PB_HOME/$NAME/"
  echo "==> scaffolded from $TEMPLATE_DIR"
fi
mkdir -p "$PB_HOME/$NAME/pb_migrations" "$PB_HOME/$NAME/pb_hooks" "$PB_HOME/$NAME/pb_public"
chown -R pocketbase:pocketbase "$PB_HOME/$NAME" 2>/dev/null || true
echo "==> ready $PB_HOME/$NAME (pb_migrations, pb_hooks, pb_public)"

# ---- starter schema: plain pb_migrations files, applied by PocketBase ------
if [ -n "$SCHEMA" ]; then
  n=0
  for f in "$SCHEMA_DIR/$SCHEMA"/*.js; do
    [ -f "$f" ] || continue
    cp "$f" "$PB_HOME/$NAME/pb_migrations/"
    n=$((n + 1))
  done
  chown -R pocketbase:pocketbase "$PB_HOME/$NAME/pb_migrations" 2>/dev/null || true
  echo "==> starter '$SCHEMA': $n migration file(s) copied to $PB_HOME/$NAME/pb_migrations"
  echo "    (PocketBase applies them itself on first start — plain pb_migrations, no core changes)"
fi

# ---- regenerate units + Caddyfile, start the service -----------------------
"$PB_HOME/scripts/generate.sh" "$CONF"
systemctl enable --now "pocketbase-$NAME"

echo ""
if [ -n "$DOMAIN" ]; then
  echo "Done. Next:"
  echo "  point DNS for $DOMAIN at this VPS (A record), then"
  echo "  open https://$DOMAIN/_/ to create the superuser"
  echo "  (or curl http://127.0.0.1:$PORT/_/ to check it's serving)"
else
  echo "Done. No domain given — the instance is served on http://127.0.0.1:$PORT only."
  echo "  Open http://127.0.0.1:$PORT/_/ to create the superuser (add a domain later when you want HTTPS)."
fi
