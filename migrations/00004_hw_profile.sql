-- =====================================================================
-- 00004: Uskuna profili (Kompyuterlar sahifasi filtrlari va analitika kesimlari uchun).
--
-- hardware_components.type — komponent turi: RAM "DDR4", disk "NVMe" | "SSD" | "HDD".
--   Yangi agentlar yuboradi; eskilarida bo'sh ('').
--
-- device_hw_profile — har kompyuterga bitta qator: komponentlar ro'yxatidan hisoblangan
--   "bir qarashda" ma'lumot (protsessor ishlab chiqaruvchisi, avlodi, RAM hajmi va turi ...).
--   Server inventar kelganda yangilaydi (internal/server/hwprofile). Filtr va GROUP BY'lar
--   har safar komponentlar jadvalini aylanib chiqmasligi uchun — 500 ming kompyuterda ham tez.
--   Bo'sh qator ('') / NULL — ma'lumot yo'q ("Noma'lum").
-- =====================================================================

-- +goose Up
ALTER TABLE hardware_components ADD COLUMN type TEXT NOT NULL DEFAULT '';

CREATE TABLE device_hw_profile (
    device_id    UUID PRIMARY KEY REFERENCES devices (id) ON DELETE CASCADE,
    cpu_vendor   TEXT     NOT NULL DEFAULT '',  -- Intel | AMD | Apple | boshqa nom
    cpu_gen      TEXT     NOT NULL DEFAULT '',  -- "Intel Core 8-avlod", "AMD Ryzen 5000", "Intel Celeron" ...
    cpu_gen_sort INT      NOT NULL DEFAULT 0,   -- avlodlarni yangidan eskiga saralash uchun
    cpu_model    TEXT     NOT NULL DEFAULT '',  -- "Core i5-8400" (reklama so'zlarisiz)
    gpu_model    TEXT     NOT NULL DEFAULT '',  -- asosiy videokarta (diskret bo'lsa — o'sha)
    gpu_vendor   TEXT     NOT NULL DEFAULT '',  -- Intel | NVIDIA | AMD ...
    gpu_type     TEXT     NOT NULL DEFAULT '',  -- integrated | discrete
    ram_gb       INT,                           -- jami, butun GB (8, 16 ...)
    ram_type     TEXT     NOT NULL DEFAULT '',  -- DDR3 | DDR4 | DDR5 ...
    disk_type    TEXT     NOT NULL DEFAULT '',  -- NVMe | SSD | HDD (bir nechta bo'lsa — eng tezi)
    disk_gb      INT,                           -- barcha ichki disklar jami
    has_camera   BOOLEAN,                       -- NULL — agent kamerani tekshirmaydi (eski versiya)
    logic        SMALLINT NOT NULL DEFAULT 0,   -- hisoblash mantig'i versiyasi (o'zgarsa — qayta hisoblanadi)
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE device_hw_profile;
ALTER TABLE hardware_components DROP COLUMN type;
