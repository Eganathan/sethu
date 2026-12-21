#!/usr/bin/env bash
# Installs or upgrades Sethu on a Linux server. Run as root.
#
#   curl -fsSL https://raw.githubusercontent.com/Eganathan/sethu/master/deploy/install.sh | sudo bash
#
# For a private copy of the repository, give a read-only token for it:
#   GITHUB_TOKEN=... sudo -E bash install.sh
#
# Settings (all optional):
#   SETHU_VERSION  a release tag such as v1.0.0 (default: the latest)
#   SETHU_ADDR     where to listen on a new install (default 127.0.0.1:3000)
#   SETHU_DIR      where it lives (default /opt/sethu)
#   SETHU_ARCHIVE  install from a .tar.gz already on this machine
#
# Running it again upgrades: the data is copied aside first, and the old
# program comes back if the new one does not start.
set -euo pipefail

REPO=Eganathan/sethu
DIR=${SETHU_DIR:-/opt/sethu}
ADDR=${SETHU_ADDR:-127.0.0.1:3000}
say() { printf '%s\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || die "run this as root (sudo)"
[ "$(uname -s)" = Linux ] || die "this installer is for Linux; elsewhere, unpack the release and run ./sethu"
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "unsupported processor: $(uname -m)" ;;
esac
FILE="sethu-linux-$ARCH.tar.gz"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

# --- fetch ---
get() { # get URL OUT: with the token, if there is one
  if [ -n "${GITHUB_TOKEN:-}" ]; then
    curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" -H "Accept: ${3:-application/vnd.github+json}" "$1" -o "$2"
  else
    curl -fsSL "$1" -o "$2"
  fi
}
asset() { # asset NAME OUT: a file of the chosen release
  if [ -z "${GITHUB_TOKEN:-}" ]; then
    local from="latest/download"
    [ -n "${SETHU_VERSION:-}" ] && from="download/$SETHU_VERSION"
    get "https://github.com/$REPO/releases/$from/$1" "$2"
    return
  fi
  # A private repository serves its files only through the API, by number.
  local url
  url=$(awk -v want="$1" '/"url": *".*\/releases\/assets\// { gsub(/[",]/, ""); url=$2 }
    /"name": / { gsub(/[",]/, ""); if ($2 == want) { print url; exit } }' "$TMP/release.json")
  [ -n "$url" ] || die "the release has no file called $1"
  get "$url" "$2" application/octet-stream
}

if [ -n "${SETHU_ARCHIVE:-}" ]; then
  cp "$SETHU_ARCHIVE" "$TMP/$FILE"
else
  command -v curl >/dev/null || die "curl is needed: apt install curl"
  if [ -n "${GITHUB_TOKEN:-}" ]; then
    which="latest"
    [ -n "${SETHU_VERSION:-}" ] && which="tags/$SETHU_VERSION"
    get "https://api.github.com/repos/$REPO/releases/$which" "$TMP/release.json" || die "no release found, or the token cannot read $REPO"
  fi
  say "Downloading $FILE"
  asset "$FILE" "$TMP/$FILE" || die "download failed (is there a release? is the repository private?)"
  asset checksums.txt "$TMP/checksums.txt" || die "the release has no checksums; not installing"
  (cd "$TMP" && grep " $FILE\$" checksums.txt | sha256sum -c --quiet -) || die "checksum does not match; not installing"
fi
tar -xzf "$TMP/$FILE" -C "$TMP" sethu
NEW=$("$TMP/sethu" version) || die "the downloaded program does not run here"

# --- install ---
id sethu >/dev/null 2>&1 || useradd --system --home-dir "$DIR" --shell /usr/sbin/nologin sethu
install -d -o sethu -g sethu -m 750 "$DIR"
SYSTEMD=; [ -d /run/systemd/system ] && SYSTEMD=1

OLD=; COPY=
if [ -x "$DIR/sethu" ]; then
  OLD=$("$DIR/sethu" version 2>/dev/null || echo unknown)
  say "Upgrading $OLD to $NEW"
  [ -n "$SYSTEMD" ] && systemctl stop sethu 2>/dev/null || true
  install -d -o sethu -g sethu -m 700 "$DIR/backups"
  COPY="$DIR/backups/before-$NEW-$(date +%Y%m%d-%H%M%S).tar.gz"
  (cd "$DIR" && find . -maxdepth 1 -type f \( -name '*.db' -o -name '*.db-wal' -o -name '*.json' -o -name 'sethu.env' \) -print0 |
    tar -czf "$COPY" --null -T -)
  chmod 600 "$COPY"
  cp -p "$DIR/sethu" "$DIR/sethu.previous"
  ls -1t "$DIR"/backups/*.tar.gz | tail -n +4 | xargs -r rm -f # keep three
  say "Data copied to $COPY"
else
  say "Installing Sethu $NEW in $DIR"
fi
# Scripts that jobs and webhooks can run. Sethu reads them; only root writes,
# unless you choose to allow editing from the browser.
[ -d "$DIR/scripts" ] || install -d -o root -g sethu -m 750 "$DIR/scripts"
install -m 755 "$TMP/sethu" "$DIR/sethu"
ln -sf "$DIR/sethu" /usr/local/bin/sethu
if [ ! -f "$DIR/config.json" ]; then
  printf '{\n  "addr": "%s",\n  "db_path": "sethu.db"\n}\n' "$ADDR" > "$DIR/config.json"
  chown sethu:sethu "$DIR/config.json"
fi

if [ -z "$SYSTEMD" ]; then
  say "No systemd here. Start it with:"
  say "  su -s /bin/sh sethu -c 'cd $DIR && exec ./sethu -config config.json'"
  exit 0
fi

cat > /etc/systemd/system/sethu.service <<UNIT
[Unit]
Description=Sethu personal platform
After=network.target

[Service]
User=sethu
WorkingDirectory=$DIR
EnvironmentFile=-$DIR/sethu.env
ExecStart=$DIR/sethu -config $DIR/config.json
Restart=on-failure
RestartSec=3
UMask=0077
MemoryMax=256M
# A script that runs out of memory is killed alone; Sethu carries on.
OOMPolicy=continue
Environment=GOMEMLIMIT=200MiB
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=$DIR
PrivateTmp=true

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --quiet sethu
systemctl restart sethu

PORT=$(sed -n 's/.*"addr"[^"]*"[^"]*:\([0-9]*\)".*/\1/p' "$DIR/config.json")
healthy() {
  for _ in $(seq 1 30); do
    if command -v curl >/dev/null; then
      curl -fsS "http://127.0.0.1:${PORT:-3000}/healthz" >/dev/null 2>&1 && return 0
    else
      systemctl is-active --quiet sethu && sleep 3 && systemctl is-active --quiet sethu && return 0
    fi
    sleep 0.5
  done
  return 1
}
if ! healthy; then
  if [ -n "$OLD" ]; then
    say "The new version did not start. Putting $OLD and its data back."
    systemctl stop sethu || true
    install -m 755 "$DIR/sethu.previous" "$DIR/sethu"
    rm -f "$DIR"/*.db-wal "$DIR"/*.db-shm
    tar -xzf "$COPY" -C "$DIR"
    chown -R sethu:sethu "$DIR"
    systemctl restart sethu
  fi
  die "Sethu did not start. See: journalctl -u sethu -n 50"
fi

say "Sethu $NEW is running on port ${PORT:-3000}."
if [ -f "$DIR/owner.key" ]; then
  say "Your owner key is in $DIR/owner.key. Save it somewhere safe, then delete the file:"
  say "  sudo cat $DIR/owner.key && sudo rm $DIR/owner.key"
fi
say "Point your domain's reverse proxy at this port. If it answers 502, set \"addr\" to 0.0.0.0:${PORT:-3000} in $DIR/config.json and restart."
