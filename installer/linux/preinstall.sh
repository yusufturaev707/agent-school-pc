#!/bin/sh
# Collector uchun alohida tizim foydalanuvchisi (login qila olmaydi, root emas).
set -e
if ! getent passwd school-agent >/dev/null; then
    useradd --system --no-create-home --home-dir /var/lib/school-agent \
            --shell /usr/sbin/nologin school-agent
fi
