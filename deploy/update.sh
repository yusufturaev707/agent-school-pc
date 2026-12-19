#!/usr/bin/env bash
# Serverda yangi versiyani o'rnatish: git pull -> Go build -> admin panel build -> qayta ishga tushirish.
#
#   cd /opt/agent-school-pc && ./deploy/update.sh
#
# Kerak: git, Go (go.mod dagi versiya), Node.js 20+, sudo huquqi.
set -euo pipefail

REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
BIN=/usr/local/bin/school-server
WEB_ROOT=/var/www/school-admin
cd "$REPO_DIR"

echo "==> Kod yangilanmoqda"
git pull --ff-only

VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
TMP_BIN="$(mktemp)"
trap 'rm -f "$TMP_BIN"' EXIT

echo "==> Go server yig'ilmoqda ($VERSION)"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$TMP_BIN" ./cmd/server

echo "==> Admin panel yig'ilmoqda"
(cd web && npm ci --no-audit --no-fund && npm run build)

echo "==> O'rnatilmoqda"
sudo install -m 0755 "$TMP_BIN" "$BIN"
sudo mkdir -p "$WEB_ROOT"
sudo rsync -a --delete web/dist/ "$WEB_ROOT/"

echo "==> Qayta ishga tushirilmoqda (migratsiyalar avtomatik bajariladi)"
sudo systemctl restart school-server
sleep 2
if systemctl is-active --quiet school-server; then
    echo "Tayyor: $("$BIN" version)"
else
    echo "XATO: school-server ishga tushmadi. Loglar: journalctl -u school-server -n 50" >&2
    exit 1
fi
