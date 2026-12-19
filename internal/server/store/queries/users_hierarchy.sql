-- Foydalanuvchilar, ierarxiya va seed so'rovlari.

-- name: GetUserForLogin :one
SELECT id, username, full_name, role, region_id, district_id, school_id, password_hash
FROM users
WHERE username = $1 AND is_active;

-- name: GetActiveUser :one
SELECT id, username, full_name, role, region_id, district_id, school_id
FROM users
WHERE id = $1 AND is_active;

-- ---------------------------------------------------------------- tugun yo'li (RBAC tekshiruvi)

-- name: RegionPath :one
SELECT id AS region_id FROM regions WHERE id = $1;

-- name: DistrictPath :one
SELECT region_id, id AS district_id FROM districts WHERE id = $1;

-- name: SchoolPath :one
SELECT d.region_id, s.district_id, s.id AS school_id
FROM schools s JOIN districts d ON d.id = s.district_id
WHERE s.id = $1;

-- ---------------------------------------------------------------- breadcrumb

-- name: RegionNode :one
SELECT id, name FROM regions WHERE id = $1;

-- name: DistrictNode :one
SELECT r.id AS region_id, r.name AS region_name, d.id AS district_id, d.name AS district_name
FROM districts d JOIN regions r ON r.id = d.region_id
WHERE d.id = $1;

-- name: SchoolNode :one
SELECT r.id AS region_id, r.name AS region_name, d.id AS district_id, d.name AS district_name,
       s.id AS school_id, s.name AS school_name
FROM schools s
JOIN districts d ON d.id = s.district_id
JOIN regions r ON r.id = d.region_id
WHERE s.id = $1;

-- ---------------------------------------------------------------- ro'yxatlar

-- name: ListRegions :many
SELECT id::int AS id, name FROM regions ORDER BY name;

-- name: ListDistricts :many
SELECT id, name FROM districts WHERE region_id = $1 ORDER BY name;

-- name: ListSchools :many
SELECT id, name FROM schools WHERE district_id = $1 ORDER BY name;

-- ---------------------------------------------------------------- seed

-- name: UpsertRegion :exec
INSERT INTO regions (code, name) VALUES ($1, $2)
ON CONFLICT (code) DO NOTHING;

-- name: ListRegionCodes :many
SELECT id, code FROM regions ORDER BY id;

-- name: UpsertDistrict :one
INSERT INTO districts (region_id, code, name) VALUES ($1, $2, $3)
ON CONFLICT (region_id, code) DO UPDATE SET name = EXCLUDED.name
RETURNING id;

-- name: UpsertSchool :exec
INSERT INTO schools (district_id, code, name) VALUES ($1, $2, $3)
ON CONFLICT (district_id, code) DO UPDATE SET name = EXCLUDED.name;

-- name: CreateAdminIfMissing :exec
INSERT INTO users (username, password_hash, full_name, role)
VALUES ($1, $2, $3, 'republic')
ON CONFLICT (username) DO NOTHING;
