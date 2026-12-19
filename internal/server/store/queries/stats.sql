-- Ierarxik statistika: Respublika -> Viloyat -> Tuman -> Maktab.
-- Scope filtri devices.sql dagi kabi: region_id / district_id / school_id dan bittasi yoki hech biri.

-- name: StatsSummary :many
-- Har bir bola tugun (child_level) bo'yicha: hozirgi holat va davr ko'rsatkichlari.
--   active          — davrda kamida bir marta yoqilgan kompyuterlar
--   uptime_seconds  — davrdagi jami yoniq vaqt
--   device_days     — "kompyuter x kun" juftliklari (o'rtacha = uptime_seconds / device_days)
--   alerts          — davrdagi hardware/tamper ogohlantirishlari
WITH dev AS (
    SELECT dv.id, dv.status, dv.condition,
           (CASE sqlc.arg('child_level')::text
                WHEN 'region'   THEN dv.region_id::int
                WHEN 'district' THEN dv.district_id
                WHEN 'school'   THEN dv.school_id
                ELSE 0
            END)::int AS child_id
    FROM devices dv
    WHERE dv.uninstalled_at IS NULL
      AND (sqlc.narg('region_id')::smallint IS NULL OR dv.region_id = sqlc.narg('region_id'))
      AND (sqlc.narg('district_id')::int IS NULL OR dv.district_id = sqlc.narg('district_id'))
      AND (sqlc.narg('school_id')::int IS NULL OR dv.school_id = sqlc.narg('school_id'))
),
up AS (
    SELECT u.device_id, count(*) AS days, sum(u.seconds) AS seconds
    FROM uptime_daily u JOIN dev ON dev.id = u.device_id
    WHERE u.day >= @range_start AND u.day < @range_end
    GROUP BY u.device_id
),
al AS (
    SELECT a.device_id, count(*) AS n
    FROM device_alerts a JOIN dev ON dev.id = a.device_id
    WHERE a.occurred_at >= @range_start AND a.occurred_at < @range_end
      AND a.category IN ('hardware', 'tamper')
    GROUP BY a.device_id
)
SELECT dev.child_id::int                                          AS child_id,
       count(*)::bigint                                           AS total,
       (count(*) FILTER (WHERE dev.status = 'online'))::bigint        AS online,
       (count(*) FILTER (WHERE dev.status = 'offline'))::bigint       AS offline,
       (count(*) FILTER (WHERE dev.status = 'no_connection'))::bigint AS no_connection,
       (count(*) FILTER (WHERE dev.condition = 'broken'))::bigint     AS broken,
       count(up.device_id)::bigint                                AS active,
       coalesce(sum(up.seconds), 0)::bigint                       AS uptime_seconds,
       coalesce(sum(up.days), 0)::bigint                          AS device_days,
       coalesce(sum(al.n), 0)::bigint                             AS alerts
FROM dev
LEFT JOIN up ON up.device_id = dev.id
LEFT JOIN al ON al.device_id = dev.id
GROUP BY dev.child_id;

-- name: TopApps :many
SELECT a.app_name,
       sum(a.seconds)::bigint            AS seconds,
       count(DISTINCT a.device_id)::bigint AS devices
FROM app_usage_daily a
JOIN devices dv ON dv.id = a.device_id
WHERE a.day >= @range_start AND a.day < @range_end
  AND (sqlc.narg('region_id')::smallint IS NULL OR dv.region_id = sqlc.narg('region_id'))
  AND (sqlc.narg('district_id')::int IS NULL OR dv.district_id = sqlc.narg('district_id'))
  AND (sqlc.narg('school_id')::int IS NULL OR dv.school_id = sqlc.narg('school_id'))
GROUP BY a.app_name
ORDER BY seconds DESC
LIMIT @max_rows;

-- name: AlertsByKind :many
SELECT a.category, a.kind, count(*)::bigint AS n
FROM device_alerts a
WHERE a.occurred_at >= @range_start AND a.occurred_at < @range_end
  AND (NOT @only_open::bool OR a.resolved_at IS NULL)
  AND (sqlc.narg('region_id')::smallint IS NULL OR a.region_id = sqlc.narg('region_id'))
  AND (sqlc.narg('district_id')::int IS NULL OR a.district_id = sqlc.narg('district_id'))
  AND (sqlc.narg('school_id')::int IS NULL OR a.school_id = sqlc.narg('school_id'))
GROUP BY a.category, a.kind
ORDER BY n DESC;

-- name: LatestAlerts :many
SELECT a.id, a.device_id, dv.hostname, s.name AS school_name, a.category, a.kind,
       a.details, a.occurred_at, a.resolved_at
FROM device_alerts a
JOIN devices dv ON dv.id = a.device_id
JOIN schools s  ON s.id = a.school_id
WHERE a.occurred_at >= @range_start AND a.occurred_at < @range_end
  AND (NOT @only_open::bool OR a.resolved_at IS NULL)
  AND (sqlc.narg('region_id')::smallint IS NULL OR a.region_id = sqlc.narg('region_id'))
  AND (sqlc.narg('district_id')::int IS NULL OR a.district_id = sqlc.narg('district_id'))
  AND (sqlc.narg('school_id')::int IS NULL OR a.school_id = sqlc.narg('school_id'))
ORDER BY a.occurred_at DESC
LIMIT 200;

-- name: AgentVersionCounts :many
SELECT coalesce(dv.agent_version, '?')::text AS version, count(*)::bigint AS devices
FROM devices dv
WHERE dv.uninstalled_at IS NULL
  AND (sqlc.narg('region_id')::smallint IS NULL OR dv.region_id = sqlc.narg('region_id'))
  AND (sqlc.narg('district_id')::int IS NULL OR dv.district_id = sqlc.narg('district_id'))
  AND (sqlc.narg('school_id')::int IS NULL OR dv.school_id = sqlc.narg('school_id'))
GROUP BY 1
ORDER BY devices DESC;

-- name: UpdateResults :many
SELECT e.to_version, e.result, count(*)::bigint AS n
FROM agent_update_events e
WHERE e.occurred_at >= @range_start AND e.occurred_at < @range_end
  AND (sqlc.narg('region_id')::smallint IS NULL OR e.region_id = sqlc.narg('region_id'))
  AND (sqlc.narg('district_id')::int IS NULL OR e.district_id = sqlc.narg('district_id'))
  AND (sqlc.narg('school_id')::int IS NULL OR e.school_id = sqlc.narg('school_id'))
GROUP BY 1, 2
ORDER BY 1 DESC, 2;

-- name: Rollbacks :many
SELECT e.device_id, dv.hostname, e.from_version, e.to_version, e.reason, e.occurred_at
FROM agent_update_events e
JOIN devices dv ON dv.id = e.device_id
WHERE e.result = 'rolled_back'
  AND e.occurred_at >= @range_start AND e.occurred_at < @range_end
  AND (sqlc.narg('region_id')::smallint IS NULL OR e.region_id = sqlc.narg('region_id'))
  AND (sqlc.narg('district_id')::int IS NULL OR e.district_id = sqlc.narg('district_id'))
  AND (sqlc.narg('school_id')::int IS NULL OR e.school_id = sqlc.narg('school_id'))
ORDER BY e.occurred_at DESC
LIMIT 100;

-- ---------------------------------------------------------------- relizlar (staged rollout)

-- name: ListReleases :many
SELECT r.id, r.version, r.platform, r.channel, r.url, r.sha256, r.size_bytes,
       r.rollout_percent, r.region_ids, r.district_ids, r.is_paused, r.created_at,
       (SELECT count(*) FROM devices dv
        WHERE dv.agent_version = r.version AND dv.uninstalled_at IS NULL)::bigint AS installed_devices
FROM agent_releases r
ORDER BY r.created_at DESC
LIMIT 100;

-- name: CreateRelease :one
INSERT INTO agent_releases (version, platform, channel, url, sha256, size_bytes, signature)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: SetRollout :execrows
UPDATE agent_releases
SET rollout_percent = @rollout_percent, region_ids = @region_ids, district_ids = @district_ids,
    is_paused = @is_paused
WHERE id = @id;
