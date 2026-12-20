-- =====================================================================
-- 00005: Xavflar sahifasi uchun indekslar.
--
-- Ogohlantirishlar ro'yxati butun respublika bo'yicha ham "yangisidan" tartiblanadi
-- (ORDER BY occurred_at DESC, id DESC). Doira indeksi (alerts_scope_idx) faqat viloyat/tuman
-- tanlanganda yordam beradi, shuning uchun vaqt bo'yicha alohida indeks kerak.
-- Hal qilinmaganlar — eng ko'p ochiladigan ro'yxat: ular uchun kichik qisman indeks.
-- =====================================================================

-- +goose Up
CREATE INDEX alerts_time_idx ON device_alerts (occurred_at DESC, id DESC);
CREATE INDEX alerts_open_idx ON device_alerts (occurred_at DESC, id DESC) WHERE resolved_at IS NULL;

-- +goose Down
DROP INDEX alerts_open_idx;
DROP INDEX alerts_time_idx;
