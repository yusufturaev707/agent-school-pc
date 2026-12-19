-- =====================================================================
-- 00001: Ierarxiya, kompyuter kartochkasi, inventar, foydalanuvchilar.
-- Bular "oddiy" (vaqt bo'yicha o'smaydigan) jadvallar — PostgreSQL.
--
-- Migratsiyalar goose formatida: `school-server migrate` ularni nom tartibida
-- bajaradi va qaysilari bajarilganini `goose_db_version` jadvalida saqlaydi.
-- =====================================================================

-- +goose Up

-- ---------- Ierarxiya: Viloyat -> Tuman -> Maktab ----------
-- `code` — qisqa lotin kod (rasmiy ro'yxatdan CSV import qilishda tabiiy kalit).
CREATE TABLE regions (
    id    SMALLSERIAL PRIMARY KEY,
    code  VARCHAR(16) NOT NULL UNIQUE,
    name  TEXT        NOT NULL
);

CREATE TABLE districts (
    id         SERIAL PRIMARY KEY,
    region_id  SMALLINT    NOT NULL REFERENCES regions (id),
    code       VARCHAR(16) NOT NULL,
    name       TEXT        NOT NULL,
    UNIQUE (region_id, code)
);

CREATE TABLE schools (
    id           SERIAL PRIMARY KEY,
    district_id  INT         NOT NULL REFERENCES districts (id),
    code         VARCHAR(32) NOT NULL,
    name         TEXT        NOT NULL,
    UNIQUE (district_id, code)
);

-- ---------- Kompyuter (device) kartochkasi ----------
CREATE TYPE device_os        AS ENUM ('windows', 'linux', 'macos');
CREATE TYPE device_condition AS ENUM ('working', 'broken');          -- ishchi / buzuq (admin belgilaydi)
CREATE TYPE device_status    AS ENUM ('online', 'offline', 'no_connection');
-- online        — WebSocket ulangan, heartbeat kelyapti
-- offline       — kompyuter to'g'ri o'chirildi (agent ulanishni "shutdown" sababi bilan yopdi)
-- no_connection — ulanish kutilmaganda uzildi yoki heartbeat to'xtadi (sababi noma'lum)

CREATE TABLE devices (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id         INT          NOT NULL REFERENCES schools (id),
    -- Denormalizatsiya: statistikada har safar JOIN qilmaslik uchun.
    -- Kompyuter boshqa maktabga ko'chirilsa uchala ustun birga yangilanadi.
    district_id       INT          NOT NULL REFERENCES districts (id),
    region_id         SMALLINT     NOT NULL REFERENCES regions (id),

    hostname          TEXT         NOT NULL,
    os                device_os    NOT NULL,
    os_version        TEXT,
    agent_version     TEXT,

    condition         device_condition NOT NULL DEFAULT 'working',
    status            device_status    NOT NULL DEFAULT 'no_connection',
    status_changed_at TIMESTAMPTZ,
    last_seen_at      TIMESTAMPTZ,      -- oxirgi heartbeat (server har ~30s da paketlab yozadi)

    token_hash        TEXT         NOT NULL,   -- device token'ining SHA-256 si (token o'zi saqlanmaydi)
    software_hash     TEXT,                    -- o'rnatilgan dasturlar ro'yxati xeshi

    enrolled_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    uninstalled_at    TIMESTAMPTZ
);
CREATE INDEX devices_school_idx   ON devices (school_id);
CREATE INDEX devices_district_idx ON devices (district_id);
CREATE INDEX devices_region_idx   ON devices (region_id);
CREATE INDEX devices_status_idx   ON devices (status) WHERE uninstalled_at IS NULL;
CREATE UNIQUE INDEX devices_token_idx ON devices (token_hash);   -- REST so'rovlarida token bo'yicha qidiruv

-- ---------- Hardware inventari ----------
-- Har bir komponent alohida qator. Komponent olib qo'yilsa qator o'chirilmaydi,
-- `removed_at` to'ldiriladi — tarix saqlanib qoladi.
CREATE TABLE hardware_components (
    id             BIGSERIAL PRIMARY KEY,
    device_id      UUID        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    kind           TEXT        NOT NULL,   -- cpu | motherboard | ram | disk | gpu | nic
    serial         TEXT        NOT NULL DEFAULT '',
    model          TEXT        NOT NULL DEFAULT '',
    vendor         TEXT        NOT NULL DEFAULT '',
    slot           TEXT        NOT NULL DEFAULT '',
    capacity_bytes BIGINT,
    first_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    removed_at     TIMESTAMPTZ
);
CREATE INDEX hardware_device_idx ON hardware_components (device_id) WHERE removed_at IS NULL;

-- ---------- Ogohlantirishlar (hardware o'zgarishi, tamper, update xatosi) ----------
CREATE TABLE device_alerts (
    id           BIGSERIAL PRIMARY KEY,
    device_id    UUID        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    -- Statistikada filtrlash uchun denormalizatsiya
    region_id    SMALLINT    NOT NULL,
    district_id  INT         NOT NULL,
    school_id    INT         NOT NULL,
    category     TEXT        NOT NULL,   -- hardware | tamper | update
    kind         TEXT        NOT NULL,   -- masalan: removed | added | replaced | helper_killed ...
    details      JSONB       NOT NULL DEFAULT '{}',
    event_id     UUID        UNIQUE,     -- agentdagi hodisa ID (ULID, 16 bayt) — qayta kelsa dublikat bo'lmaydi
    occurred_at  TIMESTAMPTZ NOT NULL,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at  TIMESTAMPTZ,
    resolved_by  INT
);
CREATE INDEX alerts_device_idx ON device_alerts (device_id, occurred_at DESC);
CREATE INDEX alerts_scope_idx  ON device_alerts (region_id, district_id, school_id, occurred_at DESC);

-- ---------- O'rnatilgan dasturlar ----------
-- Joriy holat: har snapshot kelganda device bo'yicha to'liq almashtiriladi.
CREATE TABLE installed_software (
    device_id     UUID NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    version       TEXT NOT NULL DEFAULT '',
    publisher     TEXT NOT NULL DEFAULT '',
    installed_on  TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (device_id, name, version)
);

-- Tarix: qachon nima o'rnatildi / o'chirildi.
CREATE TABLE software_changes (
    id          BIGSERIAL PRIMARY KEY,
    device_id   UUID        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    change      TEXT        NOT NULL,   -- installed | removed
    name        TEXT        NOT NULL,
    version     TEXT        NOT NULL DEFAULT '',
    detected_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX software_changes_device_idx ON software_changes (device_id, detected_at DESC);

-- ---------- Admin panel foydalanuvchilari (RBAC) ----------
CREATE TYPE user_role AS ENUM ('republic', 'region', 'district', 'school');

CREATE TABLE users (
    id             SERIAL PRIMARY KEY,
    username       TEXT      NOT NULL UNIQUE,
    password_hash  TEXT      NOT NULL,
    full_name      TEXT      NOT NULL DEFAULT '',
    role           user_role NOT NULL,
    -- Rolga mos bitta ID to'ldiriladi: region -> region_id, district -> district_id ...
    region_id      SMALLINT  REFERENCES regions (id),
    district_id    INT       REFERENCES districts (id),
    school_id      INT       REFERENCES schools (id),
    is_active      BOOLEAN   NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT users_scope_ck CHECK (
        (role = 'republic')
        OR (role = 'region'   AND region_id   IS NOT NULL)
        OR (role = 'district' AND district_id IS NOT NULL)
        OR (role = 'school'   AND school_id   IS NOT NULL)
    )
);

-- ---------- Boshqariladigan o'chirish: bir martalik ruxsat kodlari ----------
CREATE TABLE uninstall_codes (
    nonce       TEXT PRIMARY KEY,
    device_id   UUID        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    issued_by   INT         NOT NULL REFERENCES users (id),
    issued_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ
);

-- ---------- Agent versiyalari va staged rollout ----------
CREATE TABLE agent_releases (
    id           SERIAL PRIMARY KEY,
    version      TEXT    NOT NULL,
    platform     TEXT    NOT NULL,          -- windows-amd64 | linux-amd64 | darwin-arm64 ...
    channel      TEXT    NOT NULL DEFAULT 'stable',
    url          TEXT    NOT NULL,
    sha256       TEXT    NOT NULL,
    size_bytes   BIGINT  NOT NULL,
    signature    TEXT    NOT NULL,          -- Ed25519 imzo (build kompyuterda qo'yiladi)
    -- Staged rollout: 1 -> 10 -> 50 -> 100 foiz
    rollout_percent SMALLINT NOT NULL DEFAULT 0 CHECK (rollout_percent BETWEEN 0 AND 100),
    -- Bo'sh bo'lsa — hamma viloyat/tuman. Aks holda faqat shu ro'yxatdagilar.
    region_ids   SMALLINT[] NOT NULL DEFAULT '{}',
    district_ids INT[]      NOT NULL DEFAULT '{}',
    is_paused    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (version, platform, channel)
);

-- Har bir kompyuterdagi update/rollback tarixi
CREATE TABLE agent_update_events (
    id            BIGSERIAL PRIMARY KEY,
    device_id     UUID        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    region_id     SMALLINT    NOT NULL,
    district_id   INT         NOT NULL,
    school_id     INT         NOT NULL,
    from_version  TEXT        NOT NULL DEFAULT '',
    to_version    TEXT        NOT NULL DEFAULT '',
    result        TEXT        NOT NULL,     -- installed | rolled_back | failed
    reason        TEXT        NOT NULL DEFAULT '',
    event_id      UUID        UNIQUE,
    occurred_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX update_events_scope_idx ON agent_update_events (region_id, district_id, occurred_at DESC);

-- +goose Down
DROP TABLE agent_update_events;
DROP TABLE agent_releases;
DROP TABLE uninstall_codes;
DROP TABLE users;
DROP TYPE user_role;
DROP TABLE software_changes;
DROP TABLE installed_software;
DROP TABLE device_alerts;
DROP TABLE hardware_components;
DROP TABLE devices;
DROP TYPE device_status;
DROP TYPE device_condition;
DROP TYPE device_os;
DROP TABLE schools;
DROP TABLE districts;
DROP TABLE regions;
