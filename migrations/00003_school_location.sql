-- =====================================================================
-- 00003: Maktab joylashuvi (xarita uchun).
--
-- Koordinatalar WGS84 (GPS) darajalarida. Ikkalasi ham bo'sh yoki ikkalasi ham
-- to'ldirilgan bo'lishi shart; qiymat O'zbekiston atrofidagi to'rtburchakdan
-- chiqmasligi kerak (kenglik va uzunlik almashib qolgan xatolarni ushlaydi).
-- Kompyuterlarning alohida koordinatasi yo'q — ular maktab nuqtasi atrofida ko'rsatiladi.
-- =====================================================================

-- +goose Up
ALTER TABLE schools
    ADD COLUMN latitude  DOUBLE PRECISION,
    ADD COLUMN longitude DOUBLE PRECISION,
    ADD CONSTRAINT schools_location_chk CHECK (
        (latitude IS NULL) = (longitude IS NULL)
        AND (latitude IS NULL OR (latitude BETWEEN 37 AND 46 AND longitude BETWEEN 55 AND 74))
    );

-- +goose Down
ALTER TABLE schools
    DROP CONSTRAINT schools_location_chk,
    DROP COLUMN latitude,
    DROP COLUMN longitude;
