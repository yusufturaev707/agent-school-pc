-- =====================================================================
-- 00007: Tashqi qurilmalar (klaviatura, sichqoncha, fleshka, kamera, monitor, printer...),
-- dastur ikonkalari va o'rnatilgan dasturlar haqida qo'shimcha ma'lumot.
--
-- device_peripherals — har kompyuterda ko'rilgan har bir tashqi qurilma (hozir ulanganmi + vaqtlar).
--   Agent faqat "hozir ulanganlar" suratini yuboradi; server oldingi holat bilan solishtirib
--   peripheral_events ga "ulandi / uzildi" yozadi (fleshka tarixi shu yerdan ko'rinadi).
-- app_icons — PNG ikonka (xesh bo'yicha bitta nusxa: Chrome ikonkasi minglab kompyuterda bir xil).
-- device_app_icons — kompyuterdagi "kalit -> ikonka" bog'lanishi (exe:chrome.exe -> xesh).
--   Bir kompyuterda 5+ turli dasturga tegishli xesh — o'rnatuvchining umumiy ikonkasi (generic).
-- =====================================================================

-- +goose Up
CREATE TABLE device_peripherals (
    device_id            UUID        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    key                  TEXT        NOT NULL,  -- protocol.Peripheral.Key(): "kind:id"
    kind                 TEXT        NOT NULL,
    name                 TEXT        NOT NULL,
    vendor               TEXT        NOT NULL DEFAULT '',
    serial               TEXT        NOT NULL DEFAULT '',
    bus                  TEXT        NOT NULL DEFAULT '',
    usb_id               TEXT        NOT NULL DEFAULT '',
    capacity_bytes       BIGINT,
    detail               TEXT        NOT NULL DEFAULT '',
    connected            BOOLEAN     NOT NULL DEFAULT TRUE,
    first_seen_at        TIMESTAMPTZ NOT NULL,
    last_connected_at    TIMESTAMPTZ NOT NULL,
    last_disconnected_at TIMESTAMPTZ,
    connect_count        INTEGER     NOT NULL DEFAULT 1,
    PRIMARY KEY (device_id, key)
);

CREATE TABLE peripheral_events (
    id         BIGSERIAL   PRIMARY KEY,
    device_id  UUID        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    time       TIMESTAMPTZ NOT NULL,
    key        TEXT        NOT NULL,
    kind       TEXT        NOT NULL,
    name       TEXT        NOT NULL,
    action     TEXT        NOT NULL CHECK (action IN ('connected', 'disconnected'))
);
CREATE INDEX peripheral_events_device_time_idx ON peripheral_events (device_id, time DESC);

ALTER TABLE devices
    ADD COLUMN peripherals_hash TEXT,          -- oxirgi qabul qilingan surat (o'zgarmasa qayta yozilmaydi)
    ADD COLUMN peripherals_at   TIMESTAMPTZ;   -- NULL — agent tashqi qurilmalarni hali yubormagan (eski versiya)

CREATE TABLE app_icons (
    sha256     TEXT        PRIMARY KEY CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    png        BYTEA       NOT NULL,
    generic    BOOLEAN     NOT NULL DEFAULT FALSE, -- o'rnatuvchining umumiy ikonkasi: ko'rsatilmaydi
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE device_app_icons (
    device_id  UUID        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    key        TEXT        NOT NULL,
    sha256     TEXT        NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, key)
);
-- Global tanlov (boshqaruv markazidagi "eng ko'p ishlatilgan dasturlar"): kalit bo'yicha eng ko'p xesh
CREATE INDEX device_app_icons_key_idx ON device_app_icons (key, sha256);

ALTER TABLE installed_software
    ADD COLUMN size_bytes BIGINT,
    ADD COLUMN location   TEXT NOT NULL DEFAULT '',
    ADD COLUMN scope      TEXT NOT NULL DEFAULT '',
    ADD COLUMN icon_key   TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE installed_software
    DROP COLUMN icon_key,
    DROP COLUMN scope,
    DROP COLUMN location,
    DROP COLUMN size_bytes;
DROP TABLE device_app_icons;
DROP TABLE app_icons;
ALTER TABLE devices
    DROP COLUMN peripherals_at,
    DROP COLUMN peripherals_hash;
DROP TABLE peripheral_events;
DROP TABLE device_peripherals;
