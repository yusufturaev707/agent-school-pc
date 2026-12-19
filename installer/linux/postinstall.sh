#!/bin/sh
# O'rnatish logikasi Windows bilan bir xil: enroll (maktab tanlash + inventar) -> guardian install.
set -e

AGENT_DIR=$(ls -d /opt/school-agent/versions/*/ | sort -V | tail -n 1)
VERSION=$(basename "$AGENT_DIR")
AGENT="$AGENT_DIR/agent"

systemd-tmpfiles --create /usr/lib/tmpfiles.d/school-agent.conf || true

# Yangilash (upgrade) bo'lsa — config allaqachon bor, faqat xizmatlarni yangilaymiz
if [ ! -f /etc/school-agent/config.yaml ]; then
    if [ -n "$SCHOOL_AGENT_SERVER" ] && [ -n "$SCHOOL_AGENT_ENROLL_TOKEN" ]; then
        if [ -n "$SCHOOL_AGENT_SCHOOL_ID" ]; then
            "$AGENT" enroll --server "$SCHOOL_AGENT_SERVER" --token "$SCHOOL_AGENT_ENROLL_TOKEN" \
                --school-id "$SCHOOL_AGENT_SCHOOL_ID"
        else
            # Interaktiv tanlov — paket menejeri stdin'ni yopadi, shuning uchun terminalga ulanamiz
            "$AGENT" enroll --server "$SCHOOL_AGENT_SERVER" --token "$SCHOOL_AGENT_ENROLL_TOKEN" \
                </dev/tty >/dev/tty
        fi
    else
        echo "-----------------------------------------------------------------"
        echo " School Agent o'rnatildi, lekin hali maktabga biriktirilmagan."
        echo " Quyidagini bajaring:"
        echo "   sudo $AGENT enroll --server https://api.example.uz --token <TOKEN>"
        echo "   sudo /opt/school-agent/guardian install --version $VERSION"
        echo "-----------------------------------------------------------------"
        exit 0
    fi
fi

/opt/school-agent/guardian install --version "$VERSION"
