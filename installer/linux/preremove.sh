#!/bin/sh
# Boshqariladigan o'chirish: server ruxsat kodi bo'lmasa paket O'CHIRILMAYDI
# (skript xato bilan tugasa dpkg/rpm o'chirishni to'xtatadi).
#
#   sudo SCHOOL_AGENT_UNINSTALL_CODE=<kod> apt remove school-agent
set -e

# Yangilash paytida ham preremove chaqiriladi — u holda hech narsa qilmaymiz.
#   deb: $1 = remove | purge | upgrade ...      rpm: $1 = 0 (o'chirish) | 1 (yangilash)
case "$1" in
    remove|purge|0) ;;
    *) exit 0 ;;
esac

[ -f /etc/school-agent/config.yaml ] || exit 0   # enroll qilinmagan — tozalaydigan narsa yo'q

if [ -n "$SCHOOL_AGENT_UNINSTALL_CODE" ]; then
    /opt/school-agent/current/agent uninstall --code "$SCHOOL_AGENT_UNINSTALL_CODE"
else
    /opt/school-agent/current/agent uninstall </dev/tty >/dev/tty
fi
