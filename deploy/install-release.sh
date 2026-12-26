#!/usr/bin/env bash
# Tayyor paketni (deploy/build-release.ps1 yig'gan) serverga o'rnatish yoki yangilash.
# Serverda Go va Node.js kerak emas.
#
#   mkdir -p /tmp/school-release && tar -xzf school-server-<ver>-linux-amd64.tar.gz -C /tmp/school-release
#   sudo bash /tmp/school-release/install-release.sh
#
# Birinchi marta: config.yaml va command.key hali yo'q bo'lsa, skript nima qilishni aytib to'xtaydi.
set -euo pipefail

SRC="$(cd "$(dirname "$0")" && pwd)"
BIN=/usr/local/bin/school-server
WEB_ROOT=/var/www/school-admin
CONF_DIR=/etc/school-server
CONF="$CONF_DIR/config.yaml"
UNIT=/etc/systemd/system/school-server.service
PORT="${SCHOOL_PORT:-5008}"

[ "$(id -u)" -eq 0 ] || { echo "root (sudo) bilan ishga tushiring" >&2; exit 1; }
[ -f "$SRC/school-server" ] || { echo "$SRC/school-server topilmadi" >&2; exit 1; }

echo "==> Versiya: $(cat "$SRC/VERSION" 2>/dev/null || echo '?')"

# Tizim foydalanuvchisi
if ! id school >/dev/null 2>&1; then
    echo "==> 'school' tizim foydalanuvchisi yaratilmoqda"
    useradd --system --no-create-home --shell /usr/sbin/nologin school
fi

# Binary (avval vaqtinchalik faylga, keyin atomik almashtirish)
echo "==> Binary: $BIN"
install -m 0755 "$SRC/school-server" "$BIN.new"
mv -f "$BIN.new" "$BIN"

# Admin panel
if [ -d "$SRC/web" ]; then
    echo "==> Admin panel: $WEB_ROOT"
    mkdir -p "$WEB_ROOT"
    if command -v rsync >/dev/null; then
        rsync -a --delete "$SRC/web/" "$WEB_ROOT/"
    else
        rm -rf "${WEB_ROOT:?}"/* && cp -a "$SRC/web/." "$WEB_ROOT/"
    fi
    find "$WEB_ROOT" -type d -exec chmod 0755 {} + && find "$WEB_ROOT" -type f -exec chmod 0644 {} +
fi
install -d -m 0755 /var/www/school-downloads

# systemd xizmati — faqat birinchi marta (keyin qo'lda o'zgartirilgan bo'lishi mumkin)
if [ ! -f "$UNIT" ]; then
    echo "==> systemd xizmati o'rnatilmoqda"
    install -m 0644 "$SRC/school-server.service" "$UNIT"
    systemctl daemon-reload
    systemctl enable school-server
fi

# Sozlamalar — birinchi marta namunadan, keyin hech qachon ustidan yozilmaydi
if [ ! -f "$CONF" ]; then
    install -d -m 0750 -o root -g school "$CONF_DIR"
    install -m 0640 -o root -g school "$SRC/config.example.yaml" "$CONF"
    cat <<EOF

!! $CONF yaratildi. Endi uni to'ldiring:
     sudo nano $CONF
       database_url  -> postgres://school:PAROL@DB_SERVER_IP:5432/school?sslmode=require
       jwt_secret    -> $(openssl rand -hex 32 2>/dev/null || echo '<openssl rand -hex 32>')
       enroll_token  -> $(openssl rand -hex 24 2>/dev/null || echo '<openssl rand -hex 24>')
   Keyin skriptni qayta ishga tushiring.
EOF
    exit 0
fi

if [ ! -f "$CONF_DIR/command.key" ]; then
    echo "==> Imzolash kaliti yaratilmoqda: $CONF_DIR/command.key (zaxira nusxasini oling!)"
    "$BIN" keygen -out "$CONF_DIR/command.key"
    chown root:school "$CONF_DIR/command.key"
    chmod 0640 "$CONF_DIR/command.key"
fi

if grep -Eq '^(jwt_secret|enroll_token|database_url):.*(change-me|DB_SERVER_IP)' "$CONF"; then
    echo "XATO: $CONF da hali 'change-me' yoki DB_SERVER_IP qiymatlari bor" >&2
    exit 1
fi

echo "==> Migratsiyalar (masofadagi PostgreSQL)"
runuser -u school -- "$BIN" migrate -config "$CONF"

echo "==> Qayta ishga tushirilmoqda"
systemctl restart school-server
for _ in $(seq 1 15); do
    if curl -fsS "http://127.0.0.1:$PORT/api/health" >/dev/null 2>&1; then
        echo "Tayyor: $("$BIN" version) — http://127.0.0.1:$PORT/api/health OK"
        exit 0
    fi
    sleep 1
done
echo "XATO: server javob bermadi. Loglar: journalctl -u school-server -n 50" >&2
exit 1
