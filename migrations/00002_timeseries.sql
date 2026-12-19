-- =====================================================================
-- 00002: Vaqt bo'yicha hodisalar — TimescaleDB hypertable'lari.
--
-- Nega TimescaleDB?  500 000 kompyuter x kuniga yuzlab hodisa = milliardlab qator.
-- Hypertable ma'lumotni vaqt bo'yicha "chunk"larga bo'ladi, eski chunk'larni
-- siqadi (compression) va o'chiradi (retention). Continuous aggregate esa
-- soatlik/kunlik yig'indilarni oldindan hisoblab qo'yadi — dashboard tez ishlaydi.
--
-- Dublikatdan himoya: agent bufer tufayli bitta hodisani 2 marta yuborishi
-- mumkin (ack yetib kelmasa). Shuning uchun har hodisada `event_id` bor va
-- (event_id, time) unikal — INSERT ... ON CONFLICT DO NOTHING.
-- (Hypertable'da unikal indeks albatta vaqt ustunini o'z ichiga olishi shart.)
--
-- Server hodisalarni `pgx.CopyFrom` bilan paketlab yozadi: avval vaqtinchalik
-- jadvalga COPY, keyin INSERT ... SELECT ... ON CONFLICT DO NOTHING.
-- =====================================================================

-- +goose Up

CREATE EXTENSION IF NOT EXISTS timescaledb;

-- ---------- 1) Yoqilish / o'chirish hodisalari ----------
-- kind: boot | shutdown | sleep | wake | agent_start | agent_stop | unclean_shutdown
CREATE TABLE power_events (
    time       TIMESTAMPTZ NOT NULL,
    device_id  UUID        NOT NULL,
    kind       TEXT        NOT NULL,
    event_id   UUID        NOT NULL
);
SELECT create_hypertable('power_events', 'time', chunk_time_interval => INTERVAL '7 days');
CREATE UNIQUE INDEX power_events_uq ON power_events (event_id, time);
CREATE INDEX power_events_device_idx ON power_events (device_id, time DESC);

-- ---------- 2) "Yoniq edi" bo'laklari (uptime) ----------
-- Agent kompyuter yoniq bo'lgan vaqtni 5 daqiqalik soat chegaralari bo'yicha
-- kesib yuboradi: [10:00:00, 10:05:00), [10:05:00, 10:07:13) ...
-- Bitta bo'lak hech qachon yarim tundan oshmaydi => kunlik yig'indi aniq.
-- Internet yo'q paytda ham agent buferga yozadi, shuning uchun bu jadval
-- "aloqa yo'q edi, lekin kompyuter yoniq edi" holatini ham aniq ko'rsatadi.
CREATE TABLE uptime_samples (
    time       TIMESTAMPTZ NOT NULL,      -- bo'lak boshi
    end_time   TIMESTAMPTZ NOT NULL,      -- bo'lak oxiri
    device_id  UUID        NOT NULL,
    seconds    INT         NOT NULL CHECK (seconds BETWEEN 0 AND 300),
    event_id   UUID        NOT NULL
);
SELECT create_hypertable('uptime_samples', 'time', chunk_time_interval => INTERVAL '1 day');
CREATE UNIQUE INDEX uptime_samples_uq ON uptime_samples (event_id, time);
CREATE INDEX uptime_samples_device_idx ON uptime_samples (device_id, time DESC);

-- ---------- 3) Dastur ishlatilishi (foreground oyna) ----------
CREATE TABLE app_usage (
    time          TIMESTAMPTZ NOT NULL,   -- sessiya boshi
    end_time      TIMESTAMPTZ NOT NULL,
    device_id     UUID        NOT NULL,
    app_name      TEXT        NOT NULL,   -- masalan: chrome.exe
    exe_path      TEXT        NOT NULL DEFAULT '',
    duration_sec  INT         NOT NULL,
    event_id      UUID        NOT NULL
);
SELECT create_hypertable('app_usage', 'time', chunk_time_interval => INTERVAL '1 day');
CREATE UNIQUE INDEX app_usage_uq ON app_usage (event_id, time);
CREATE INDEX app_usage_device_idx ON app_usage (device_id, time DESC);

-- ---------- 4) Aloqa holati o'zgarishlari (online <-> offline/no_connection) ----------
-- Faqat O'ZGARISH yoziladi (har heartbeat emas) — aks holda kuniga 700 mln qator bo'lardi.
CREATE TABLE status_events (
    time       TIMESTAMPTZ   NOT NULL,
    device_id  UUID          NOT NULL,
    status     device_status NOT NULL,
    reason     TEXT          NOT NULL DEFAULT ''   -- connect | heartbeat | disconnect | timeout | shutdown | agent_stop
);
SELECT create_hypertable('status_events', 'time', chunk_time_interval => INTERVAL '7 days');
CREATE INDEX status_events_device_idx ON status_events (device_id, time DESC);

-- ---------- 5) Agentdan kelgan ERROR loglar ----------
CREATE TABLE agent_logs (
    time       TIMESTAMPTZ NOT NULL,
    device_id  UUID        NOT NULL,
    level      TEXT        NOT NULL,
    message    TEXT        NOT NULL,
    attrs      JSONB       NOT NULL DEFAULT '{}',
    event_id   UUID        NOT NULL
);
SELECT create_hypertable('agent_logs', 'time', chunk_time_interval => INTERVAL '7 days');
CREATE UNIQUE INDEX agent_logs_uq ON agent_logs (event_id, time);
CREATE INDEX agent_logs_device_idx ON agent_logs (device_id, time DESC);


-- =====================================================================
-- Continuous aggregate'lar (oldindan hisoblangan yig'indilar)
--
-- materialized_only = false  => hali hisoblanmagan eng yangi ma'lumot ham
--                               so'rovga avtomatik qo'shiladi (real-time).
-- start_offset = 32 days      => agent 30 kungacha offline bo'lib, keyin
--                               buferini yuborsa ham, yig'indi qayta hisoblanadi.
--                               (Timescale faqat o'zgargan oraliqni qayta hisoblaydi,
--                                shuning uchun katta oyna qimmat emas.)
-- Kunlik bucket'lar O'zbekiston vaqti (Asia/Tashkent, UTC+5) bo'yicha
-- kesiladi — aks holda "kun" ertalab soat 05:00 da boshlanib qolardi.
-- =====================================================================

CREATE MATERIALIZED VIEW uptime_daily
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT time_bucket('1 day', time, 'Asia/Tashkent') AS day,
       device_id,
       sum(seconds)::BIGINT       AS seconds
FROM uptime_samples
GROUP BY day, device_id
WITH NO DATA;

SELECT add_continuous_aggregate_policy('uptime_daily',
    start_offset => INTERVAL '32 days', end_offset => INTERVAL '1 hour',
    schedule_interval => INTERVAL '30 minutes');

CREATE MATERIALIZED VIEW app_usage_hourly
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT time_bucket('1 hour', time) AS hour,
       device_id,
       app_name,
       sum(duration_sec)::BIGINT  AS seconds
FROM app_usage
GROUP BY hour, device_id, app_name
WITH NO DATA;

SELECT add_continuous_aggregate_policy('app_usage_hourly',
    start_offset => INTERVAL '32 days', end_offset => INTERVAL '10 minutes',
    schedule_interval => INTERVAL '15 minutes');

CREATE MATERIALIZED VIEW app_usage_daily
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT time_bucket('1 day', time, 'Asia/Tashkent') AS day,
       device_id,
       app_name,
       sum(duration_sec)::BIGINT  AS seconds
FROM app_usage
GROUP BY day, device_id, app_name
WITH NO DATA;

SELECT add_continuous_aggregate_policy('app_usage_daily',
    start_offset => INTERVAL '32 days', end_offset => INTERVAL '1 hour',
    schedule_interval => INTERVAL '30 minutes');


-- =====================================================================
-- Siqish (compression) va saqlash muddati (retention)
-- Xom ma'lumot 13 oy saqlanadi; kunlik yig'indilar (uptime_daily,
-- app_usage_daily) muddatsiz qoladi — yillik hisobotlar ular asosida.
-- =====================================================================

ALTER TABLE power_events   SET (timescaledb.compress, timescaledb.compress_segmentby = 'device_id');
ALTER TABLE uptime_samples SET (timescaledb.compress, timescaledb.compress_segmentby = 'device_id');
ALTER TABLE app_usage      SET (timescaledb.compress, timescaledb.compress_segmentby = 'device_id');
ALTER TABLE status_events  SET (timescaledb.compress, timescaledb.compress_segmentby = 'device_id');
ALTER TABLE agent_logs     SET (timescaledb.compress, timescaledb.compress_segmentby = 'device_id');

-- 35 kundan eski chunk'lar siqiladi (32 kunlik kechikkan bufer oynasidan keyin).
SELECT add_compression_policy('power_events',   INTERVAL '35 days');
SELECT add_compression_policy('uptime_samples', INTERVAL '35 days');
SELECT add_compression_policy('app_usage',      INTERVAL '35 days');
SELECT add_compression_policy('status_events',  INTERVAL '35 days');
SELECT add_compression_policy('agent_logs',     INTERVAL '35 days');

SELECT add_retention_policy('uptime_samples', INTERVAL '13 months');
SELECT add_retention_policy('app_usage',      INTERVAL '13 months');
SELECT add_retention_policy('status_events',  INTERVAL '13 months');
SELECT add_retention_policy('power_events',   INTERVAL '25 months');
SELECT add_retention_policy('agent_logs',     INTERVAL '3 months');

-- +goose Down
DROP MATERIALIZED VIEW app_usage_daily;
DROP MATERIALIZED VIEW app_usage_hourly;
DROP MATERIALIZED VIEW uptime_daily;
DROP TABLE agent_logs;
DROP TABLE status_events;
DROP TABLE app_usage;
DROP TABLE uptime_samples;
DROP TABLE power_events;
