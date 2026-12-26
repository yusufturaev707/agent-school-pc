-- Foydalanuvchilar va rollarni boshqarish (admin panel).
--
-- Ko'rish doirasi filtri (users.view): faqat bittasi beriladi —
--   region_id   -> shu viloyat, uning tumanlari va maktablari foydalanuvchilari
--   district_id -> shu tuman va uning maktablari foydalanuvchilari
--   school_id   -> shu maktab foydalanuvchilari
--   hech biri   -> hammasi (respublika darajasi)

-- name: ListUsers :many
SELECT u.id, u.username, u.full_name, u.role AS level, u.region_id, u.district_id, u.school_id,
       u.is_active, u.created_at, u.updated_at, u.last_login_at,
       r.id AS role_id, r.name AS role_name, r.code AS role_code, r.permissions AS role_permissions,
       coalesce(rg.name, rd.name, rs.name, '')::text AS region_name,
       coalesce(d.name, sd.name, '')::text AS district_name,
       coalesce(s.name, '')::text AS school_name,
       coalesce(rg.id, rd.id, rs.id, 0)::smallint AS path_region_id,
       coalesce(d.id, sd.id, 0)::int AS path_district_id
FROM users u
JOIN roles r ON r.id = u.role_id
LEFT JOIN regions rg   ON rg.id = u.region_id
LEFT JOIN districts d  ON d.id = u.district_id
LEFT JOIN regions rd   ON rd.id = d.region_id
LEFT JOIN schools s    ON s.id = u.school_id
LEFT JOIN districts sd ON sd.id = s.district_id
LEFT JOIN regions rs   ON rs.id = sd.region_id
WHERE (sqlc.narg(region_id)::smallint IS NULL OR coalesce(rg.id, rd.id, rs.id) = sqlc.narg(region_id))
  AND (sqlc.narg(district_id)::int IS NULL OR coalesce(d.id, sd.id) = sqlc.narg(district_id))
  AND (sqlc.narg(school_id)::int IS NULL OR s.id = sqlc.narg(school_id))
ORDER BY u.is_active DESC, CASE u.role WHEN 'republic' THEN 0 WHEN 'region' THEN 1 WHEN 'district' THEN 2 ELSE 3 END,
         lower(u.full_name), lower(u.username);

-- name: GetUserAdmin :one
-- Bitta foydalanuvchi (tahrirlash va ruxsat tekshiruvi uchun): roli va to'liq yo'li bilan.
SELECT u.id, u.username, u.role AS level, u.region_id, u.district_id, u.school_id, u.is_active,
       r.code AS role_code, r.permissions AS role_permissions,
       coalesce(u.region_id, d.region_id, sd.region_id, 0)::smallint AS path_region_id,
       coalesce(u.district_id, s.district_id, 0)::int AS path_district_id
FROM users u
JOIN roles r ON r.id = u.role_id
LEFT JOIN districts d  ON d.id = u.district_id
LEFT JOIN schools s    ON s.id = u.school_id
LEFT JOIN districts sd ON sd.id = s.district_id
WHERE u.id = $1;

-- name: CreateUser :one
INSERT INTO users (username, password_hash, full_name, role, role_id, region_id, district_id, school_id, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id;

-- name: UpdateUser :exec
UPDATE users
SET full_name = $2, role = $3, role_id = $4, region_id = $5, district_id = $6, school_id = $7,
    is_active = $8, updated_at = now(),
    -- bloklanganda faol sessiyalar ham yopiladi
    token_version = CASE WHEN $8 THEN token_version ELSE token_version + 1 END
WHERE id = $1;

-- name: SetUserPassword :one
-- Parol almashtirilganda shu paytgacha berilgan barcha tokenlar yaroqsiz bo'ladi (yangi versiya qaytadi).
UPDATE users SET password_hash = $2, token_version = token_version + 1, updated_at = now() WHERE id = $1
RETURNING token_version;

-- name: GetUserPasswordHash :one
SELECT password_hash FROM users WHERE id = $1 AND is_active;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = $1;

-- name: UserUsernameTaken :one
SELECT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower($1));

-- ---------------------------------------------------------------- rollar

-- name: ListRoles :many
SELECT r.id, r.code, r.name, r.description, r.level, r.permissions, r.is_system, r.created_at, r.updated_at,
       (SELECT count(*) FROM users u WHERE u.role_id = r.id)::int AS users_count,
       (SELECT count(*) FROM users u WHERE u.role_id = r.id AND u.is_active)::int AS active_users_count
FROM roles r
ORDER BY CASE r.level WHEN 'republic' THEN 0 WHEN 'region' THEN 1 WHEN 'district' THEN 2 ELSE 3 END,
         r.is_system DESC, CASE r.code WHEN 'admin' THEN 0 ELSE 1 END, lower(r.name);

-- name: GetRole :one
SELECT r.id, r.code, r.name, r.description, r.level, r.permissions, r.is_system,
       (SELECT count(*) FROM users u WHERE u.role_id = r.id)::int AS users_count
FROM roles r
WHERE r.id = $1;

-- name: RoleNameTaken :one
SELECT EXISTS (SELECT 1 FROM roles WHERE lower(name) = lower(@name) AND id <> @except_id);

-- name: CreateRole :one
INSERT INTO roles (name, description, level, permissions) VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: UpdateRole :exec
UPDATE roles SET name = $2, description = $3, level = $4, permissions = $5, updated_at = now()
WHERE id = $1;

-- name: DeleteRole :execrows
DELETE FROM roles r WHERE r.id = $1 AND NOT r.is_system
  AND NOT EXISTS (SELECT 1 FROM users u WHERE u.role_id = r.id);
