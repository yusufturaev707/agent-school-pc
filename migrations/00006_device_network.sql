-- =====================================================================
-- 00006: Kompyuterning tarmoq va tizim identifikatorlari (kartochka uchun).
--
-- machine_uuid — SMBIOS tizim UUID'i (OS qayta o'rnatilsa ham o'zgarmaydi);
-- local_ip / mac / net_iface — serverga chiqadigan faol tarmoq kartasi (agent yuboradi);
-- public_ip — server ulanish manzilidan o'zi aniqlaydi (NAT ortidagi maktab tashqi manzili).
-- Bo'sh — hali aniqlanmagan (eski agent yoki hali ulanmagan).
-- =====================================================================

-- +goose Up
ALTER TABLE devices
    ADD COLUMN machine_uuid  TEXT,
    ADD COLUMN local_ip      TEXT,
    ADD COLUMN mac           TEXT,
    ADD COLUMN net_iface     TEXT,
    ADD COLUMN public_ip     TEXT,
    ADD COLUMN net_seen_at   TIMESTAMPTZ;   -- tarmoq ma'lumoti oxirgi marta yangilangan vaqt

-- +goose Down
ALTER TABLE devices
    DROP COLUMN net_seen_at,
    DROP COLUMN public_ip,
    DROP COLUMN net_iface,
    DROP COLUMN mac,
    DROP COLUMN local_ip,
    DROP COLUMN machine_uuid;
