-- Admin panel: kompyuterlar ro'yxati va bitta kompyuter bo'yicha ma'lumotlar.
--
-- Ierarxiya filtri (scope): region_id / district_id / school_id dan ko'pi bilan bittasi
-- beriladi, qolganlari NULL. Pool `plan_cache_mode=force_custom_plan` bilan ochiladi —
-- shunda PostgreSQL har so'rovni aniq qiymatlar bilan rejalashtiradi va indeks ishlatadi.

-- name: CountDevices :one
SELECT count(*)
FROM devices dv
WHERE dv.uninstalled_at IS NULL
  AND (sqlc.narg('region_id')::smallint IS NULL OR dv.region_id = sqlc.narg('region_id'))
  AND (sqlc.narg('district_id')::int IS NULL OR dv.district_id = sqlc.narg('district_id'))
  AND (sqlc.narg('school_id')::int IS NULL OR dv.school_id = sqlc.narg('school_id'))
  AND (sqlc.narg('status')::device_status IS NULL OR dv.status = sqlc.narg('status'))
  AND (sqlc.narg('condition')::device_condition IS NULL OR dv.condition = sqlc.narg('condition'))
  AND (sqlc.narg('q')::text IS NULL OR dv.hostname ILIKE '%' || sqlc.narg('q') || '%');

-- name: ListDevices :many
SELECT dv.id, dv.hostname, dv.os, dv.os_version, dv.agent_version, dv.condition, dv.status,
       dv.last_seen_at, s.name AS school_name
FROM devices dv
JOIN schools s ON s.id = dv.school_id
WHERE dv.uninstalled_at IS NULL
  AND (sqlc.narg('region_id')::smallint IS NULL OR dv.region_id = sqlc.narg('region_id'))
  AND (sqlc.narg('district_id')::int IS NULL OR dv.district_id = sqlc.narg('district_id'))
  AND (sqlc.narg('school_id')::int IS NULL OR dv.school_id = sqlc.narg('school_id'))
  AND (sqlc.narg('status')::device_status IS NULL OR dv.status = sqlc.narg('status'))
  AND (sqlc.narg('condition')::device_condition IS NULL OR dv.condition = sqlc.narg('condition'))
  AND (sqlc.narg('q')::text IS NULL OR dv.hostname ILIKE '%' || sqlc.narg('q') || '%')
ORDER BY s.name, dv.hostname
LIMIT @page_limit OFFSET @page_offset;

-- name: GetDevice :one
SELECT dv.id, dv.school_id, dv.district_id, dv.region_id, dv.hostname, dv.os, dv.os_version,
       dv.agent_version, dv.condition, dv.status, dv.status_changed_at, dv.last_seen_at,
       dv.enrolled_at, dv.uninstalled_at,
       s.name AS school_name, d.name AS district_name, r.name AS region_name
FROM devices dv
JOIN schools s   ON s.id = dv.school_id
JOIN districts d ON d.id = dv.district_id
JOIN regions r   ON r.id = dv.region_id
WHERE dv.id = $1;

-- name: SetDeviceCondition :exec
UPDATE devices SET condition = $2 WHERE id = $1;

-- ---------------------------------------------------------------- timeline

-- name: UptimeSamplesInRange :many
SELECT time, end_time FROM uptime_samples
WHERE device_id = @device_id AND time < @range_end AND end_time > @range_start
ORDER BY time;

-- name: StatusEventsInRange :many
SELECT time, status FROM status_events
WHERE device_id = @device_id AND time >= @range_start AND time < @range_end
ORDER BY time;

-- name: LastStatusBefore :one
SELECT status FROM status_events
WHERE device_id = @device_id AND time < @before
ORDER BY time DESC
LIMIT 1;

-- name: PowerEventsInRange :many
SELECT time, kind FROM power_events
WHERE device_id = @device_id AND time >= @range_start AND time < @range_end
ORDER BY time;

-- name: UptimeByHour :many
SELECT time_bucket('1 hour', time, 'Asia/Tashkent')::timestamptz AS bucket, sum(seconds)::bigint AS seconds
FROM uptime_samples
WHERE device_id = @device_id AND time >= @range_start AND time < @range_end
GROUP BY bucket ORDER BY bucket;

-- name: UptimeByDay :many
SELECT day::timestamptz AS bucket, sum(seconds)::bigint AS seconds
FROM uptime_daily
WHERE device_id = @device_id AND day >= @range_start AND day < @range_end
GROUP BY day ORDER BY day;

-- name: UptimeByMonth :many
SELECT time_bucket('1 month', day, 'Asia/Tashkent')::timestamptz AS bucket, sum(seconds)::bigint AS seconds
FROM uptime_daily
WHERE device_id = @device_id AND day >= @range_start AND day < @range_end
GROUP BY bucket ORDER BY bucket;

-- ---------------------------------------------------------------- dasturlar ishlatilishi

-- name: AppUsageRaw :many
-- Qisqa oraliq (<= 2 kun): xom jadval, daqiqa aniqligi.
SELECT app_name, sum(duration_sec)::bigint AS seconds
FROM app_usage
WHERE device_id = @device_id AND time >= @range_start AND time < @range_end
GROUP BY app_name ORDER BY seconds DESC
LIMIT @max_rows;

-- name: AppUsageHourly :many
-- Uzun oraliq: soatlik yig'indi (tez).
SELECT app_name, sum(seconds)::bigint AS seconds
FROM app_usage_hourly
WHERE device_id = @device_id AND hour >= @range_start AND hour < @range_end
GROUP BY app_name ORDER BY seconds DESC
LIMIT @max_rows;

-- name: AppSessions :many
SELECT time AS start, end_time AS "end", app_name, duration_sec
FROM app_usage
WHERE device_id = @device_id AND time >= @range_start AND time < @range_end
ORDER BY time
LIMIT 5000;

-- ---------------------------------------------------------------- dasturlar, hardware

-- name: ListSoftware :many
SELECT name, version, publisher, installed_on
FROM installed_software
WHERE device_id = $1
ORDER BY lower(name);

-- name: ListSoftwareChanges :many
SELECT change, name, version, detected_at
FROM software_changes
WHERE device_id = $1
ORDER BY detected_at DESC
LIMIT $2;

-- name: ListComponents :many
SELECT kind, serial, model, vendor, slot, capacity_bytes, first_seen_at, last_seen_at, removed_at
FROM hardware_components
WHERE device_id = $1
ORDER BY removed_at NULLS FIRST, kind, slot;

-- name: ListDeviceAlerts :many
SELECT id, category, kind, details, occurred_at, resolved_at
FROM device_alerts
WHERE device_id = $1
ORDER BY occurred_at DESC
LIMIT 200;

-- name: ResolveAlert :execrows
UPDATE device_alerts SET resolved_at = now(), resolved_by = @user_id
WHERE id = @alert_id AND device_id = @device_id AND resolved_at IS NULL;

-- name: InsertUninstallCode :exec
INSERT INTO uninstall_codes (nonce, device_id, issued_by, expires_at) VALUES ($1, $2, $3, $4);
