-- =====================================================================
-- 00008: Rollar va ruxsatlar (RBAC).
--
-- Ikki mustaqil o'lchov:
--   * DARAJA (users.role, user_role enum) — foydalanuvchi QAYERNI ko'radi:
--       republic (butun respublika) | region (bitta viloyat) | district (bitta tuman) | school (bitta maktab).
--     Daraja roldan olinadi va foydalanuvchining region_id/district_id/school_id ustuni bilan birga
--     uning ko'rish doirasini (scope) belgilaydi.
--   * RUXSATLAR (roles.permissions) — o'sha doirada NIMA qila oladi: sahifalarni ko'rish va amallar.
--     Ro'yxat kodda (internal/server/auth/permissions.go); bazada faqat kodlar saqlanadi.
--
-- roles — tizim rollari (code bor, o'chirilmaydi) va admin yaratadigan qo'shimcha rollar.
--   "admin" roli doim BARCHA ruxsatlarga ega (kodda majburlanadi, keyin qo'shiladigan ruxsatlar ham).
-- users.role_id — foydalanuvchi roli. (role_id, role) juftligi roles(id, level) ga FK: foydalanuvchi
--   darajasi doim roli darajasiga teng bo'ladi (baza darajasida kafolat).
-- users.token_version — tokenga yoziladi; parol almashtirilganda yoki bloklanganda oshadi va shu
--   paytgacha berilgan barcha tokenlar darhol yaroqsiz bo'ladi (vaqtga bog'liq emas — aniq).
-- =====================================================================

-- +goose Up
CREATE TABLE roles (
    id          SERIAL PRIMARY KEY,
    code        TEXT UNIQUE,                   -- tizim rollari uchun: admin, republic, region, district, school
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    level       user_role   NOT NULL,
    permissions TEXT[]      NOT NULL DEFAULT '{}',
    is_system   BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT roles_id_level_uq UNIQUE (id, level),
    CONSTRAINT roles_system_code_ck CHECK (is_system = (code IS NOT NULL))
);
CREATE UNIQUE INDEX roles_name_uq ON roles (lower(name));

INSERT INTO roles (code, name, description, level, is_system, permissions) VALUES
('admin', 'Tizim administratori',
 'Butun respublika bo''yicha barcha huquqlar: foydalanuvchilar, rollar va ruxsatlar, agent yangilanishlari.',
 'republic', TRUE,
 ARRAY['dashboard.view','analytics.view','map.view','devices.view','devices.software','alerts.view','events.view',
       'updates.view','users.view','devices.edit','devices.command','devices.uninstall','alerts.resolve',
       'org.manage','schools.location','users.manage','roles.manage','updates.manage']),
('republic', 'Respublika boshqaruvchisi',
 'Butun respublika ma''lumotlari va boshqaruv amallari. Rollarni o''zgartira olmaydi va agent relizlarini chiqarmaydi.',
 'republic', TRUE,
 ARRAY['dashboard.view','analytics.view','map.view','devices.view','devices.software','alerts.view','events.view',
       'updates.view','users.view','devices.edit','devices.command','devices.uninstall','alerts.resolve',
       'org.manage','schools.location','users.manage']),
('region', 'Viloyat mas''uli',
 'Faqat o''z viloyati: tumanlar, maktablar va kompyuterlar. Viloyat ichida tuzilma va foydalanuvchilarni boshqaradi.',
 'region', TRUE,
 ARRAY['dashboard.view','analytics.view','map.view','devices.view','devices.software','alerts.view','events.view',
       'users.view','devices.edit','devices.command','devices.uninstall','alerts.resolve',
       'org.manage','schools.location','users.manage']),
('district', 'Tuman mas''uli',
 'Faqat o''z tumani: maktablar va kompyuterlar. Tuman maktablari va maktab foydalanuvchilarini boshqaradi.',
 'district', TRUE,
 ARRAY['dashboard.view','analytics.view','map.view','devices.view','devices.software','alerts.view','events.view',
       'users.view','devices.edit','alerts.resolve','org.manage','schools.location','users.manage']),
('school', 'Maktab mas''uli',
 'Faqat o''z maktabi kompyuterlari: holati, dasturlari, ogohlantirishlari.',
 'school', TRUE,
 ARRAY['dashboard.view','analytics.view','map.view','devices.view','devices.software','alerts.view','events.view',
       'devices.edit','alerts.resolve']);

-- Darajadan ortiqcha doira ustunlari bo'lsa tozalanadi (yangi qat'iy CHECK uchun)
UPDATE users SET region_id = NULL, district_id = NULL, school_id = NULL WHERE role = 'republic';
UPDATE users SET district_id = NULL, school_id = NULL WHERE role = 'region';
UPDATE users SET region_id = NULL, school_id = NULL WHERE role = 'district';
UPDATE users SET region_id = NULL, district_id = NULL WHERE role = 'school';

ALTER TABLE users
    ADD COLUMN role_id            INT,
    ADD COLUMN updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN last_login_at      TIMESTAMPTZ,
    ADD COLUMN token_version      INT         NOT NULL DEFAULT 0;

-- Mavjud foydalanuvchilar: respublika darajasidagilar avval hamma narsaga ega edi -> "admin",
-- qolganlari — o'z darajasidagi tizim roli.
UPDATE users u SET role_id = r.id
FROM roles r
WHERE r.code = CASE u.role WHEN 'republic' THEN 'admin' ELSE u.role::text END;

ALTER TABLE users
    ALTER COLUMN role_id SET NOT NULL,
    ADD CONSTRAINT users_role_fk FOREIGN KEY (role_id, role) REFERENCES roles (id, level),
    DROP CONSTRAINT users_scope_ck,
    ADD CONSTRAINT users_scope_ck CHECK (
        (role = 'republic' AND region_id IS NULL     AND district_id IS NULL     AND school_id IS NULL)
     OR (role = 'region'   AND region_id IS NOT NULL AND district_id IS NULL     AND school_id IS NULL)
     OR (role = 'district' AND region_id IS NULL     AND district_id IS NOT NULL AND school_id IS NULL)
     OR (role = 'school'   AND region_id IS NULL     AND district_id IS NULL     AND school_id IS NOT NULL)
    );
CREATE INDEX users_role_idx ON users (role_id);
CREATE UNIQUE INDEX users_username_lower_uq ON users (lower(username));

-- +goose Down
DROP INDEX users_username_lower_uq;
DROP INDEX users_role_idx;
ALTER TABLE users
    DROP CONSTRAINT users_scope_ck,
    DROP CONSTRAINT users_role_fk,
    DROP COLUMN token_version,
    DROP COLUMN last_login_at,
    DROP COLUMN updated_at,
    DROP COLUMN role_id,
    ADD CONSTRAINT users_scope_ck CHECK (
        (role = 'republic')
        OR (role = 'region'   AND region_id   IS NOT NULL)
        OR (role = 'district' AND district_id IS NOT NULL)
        OR (role = 'school'   AND school_id   IS NOT NULL)
    );
DROP TABLE roles;
