-- Agent bilan bog'liq so'rovlar: enrollment, autentifikatsiya, update, uninstall, inventar.

-- name: GetSchoolForEnroll :one
SELECT s.id, s.district_id, d.region_id
FROM schools s JOIN districts d ON d.id = s.district_id
WHERE s.id = $1;

-- name: CreateDevice :one
INSERT INTO devices (school_id, district_id, region_id, hostname, os, os_version, agent_version, token_hash)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id;

-- name: GetDeviceAuth :one
-- WebSocket auth va hodisalarni yozish uchun kerakli maydonlar.
SELECT id, token_hash, region_id, district_id, school_id, software_hash, agent_version, uninstalled_at
FROM devices
WHERE id = $1;

-- name: GetDeviceByToken :one
SELECT id, region_id, district_id, school_id, agent_version
FROM devices
WHERE token_hash = $1 AND uninstalled_at IS NULL;

-- ---------------------------------------------------------------- update

-- name: ListActiveReleases :many
SELECT id, version, platform, url, sha256, size_bytes, signature,
       rollout_percent, region_ids, district_ids, is_paused
FROM agent_releases
WHERE platform = $1 AND channel = $2 AND rollout_percent > 0
ORDER BY created_at DESC
LIMIT 5;

-- ---------------------------------------------------------------- uninstall

-- name: LockUninstallCode :one
SELECT nonce, used_at, expires_at
FROM uninstall_codes
WHERE nonce = $1 AND device_id = $2
FOR UPDATE;

-- name: MarkUninstallCodeUsed :exec
UPDATE uninstall_codes SET used_at = now() WHERE nonce = $1;

-- name: MarkDeviceUninstalled :exec
UPDATE devices
SET uninstalled_at = now(), status = 'offline', status_changed_at = now()
WHERE id = $1;

-- ---------------------------------------------------------------- hardware snapshot

-- name: ListActiveComponents :many
SELECT id, kind, serial, model, slot, type
FROM hardware_components
WHERE device_id = $1 AND removed_at IS NULL;

-- name: TouchComponents :exec
UPDATE hardware_components SET last_seen_at = @seen_at
WHERE id = ANY(@ids::bigint[]);

-- name: RemoveComponents :exec
UPDATE hardware_components SET removed_at = @removed_at
WHERE id = ANY(@ids::bigint[]);

-- name: InsertComponent :exec
INSERT INTO hardware_components
    (device_id, kind, serial, model, vendor, slot, capacity_bytes, type, first_seen_at, last_seen_at)
VALUES (@device_id, @kind, @serial, @model, @vendor, @slot, @capacity_bytes, @type, @seen_at, @seen_at);

-- name: SetComponentType :exec
UPDATE hardware_components SET type = @type WHERE id = @id;

-- ---------------------------------------------------------------- software snapshot

-- name: ListInstalledSoftwareKeys :many
SELECT name, version FROM installed_software WHERE device_id = $1;

-- name: InsertSoftwareChanges :copyfrom
INSERT INTO software_changes (device_id, change, name, version, detected_at) VALUES ($1, $2, $3, $4, $5);

-- name: DeleteInstalledSoftware :exec
DELETE FROM installed_software WHERE device_id = $1;

-- name: InsertInstalledSoftware :copyfrom
INSERT INTO installed_software (device_id, name, version, publisher, installed_on, size_bytes, location, scope, icon_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: SetSoftwareHash :exec
UPDATE devices SET software_hash = $2 WHERE id = $1;

-- ---------------------------------------------------------------- hodisalardan keladigan yozuvlar

-- name: InsertAlert :one
-- Yangi qo'shilgan bo'lsa id qaytadi; dublikat (event_id allaqachon bor) bo'lsa — qator yo'q.
INSERT INTO device_alerts (device_id, region_id, district_id, school_id, category, kind, details, event_id, occurred_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (event_id) DO NOTHING
RETURNING id;

-- name: InsertUpdateEvent :exec
INSERT INTO agent_update_events (device_id, region_id, district_id, school_id,
                                 from_version, to_version, result, reason, event_id, occurred_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (event_id) DO NOTHING;

-- name: UpdateAgentStatus :exec
UPDATE devices
SET agent_version = coalesce(nullif(@agent_version::text, ''), agent_version),
    os_version    = coalesce(nullif(@os_version::text, ''), os_version),
    hostname      = coalesce(nullif(@hostname::text, ''), hostname),
    machine_uuid  = coalesce(nullif(@machine_uuid::text, ''), machine_uuid),
    local_ip      = coalesce(nullif(@local_ip::text, ''), local_ip),
    mac           = coalesce(nullif(@mac::text, ''), mac),
    net_iface     = coalesce(nullif(@net_iface::text, ''), net_iface),
    net_seen_at   = CASE WHEN @local_ip::text <> '' THEN now() ELSE net_seen_at END
WHERE id = @id;

-- name: SetDevicePublicIP :exec
-- Agent ulanganda: server ko'rgan tashqi manzil (nginx ortida — X-Real-IP).
UPDATE devices
SET public_ip = @public_ip::text, net_seen_at = now()
WHERE id = @id AND public_ip IS DISTINCT FROM @public_ip::text;

-- ---------------------------------------------------------------- jonli holat (paketlab)

-- Massivlar bir xil uzunlikda: SELECT ro'yxatidagi unnest'lar ularni yonma-yon "ochadi".

-- name: InsertStatusEvents :exec
INSERT INTO status_events (time, device_id, status, reason)
SELECT unnest(@times::timestamptz[]), unnest(@device_ids::uuid[]),
       unnest(@statuses::device_status[]), unnest(@reasons::text[]);

-- name: UpdateDeviceStatuses :exec
UPDATE devices d SET status = v.status, status_changed_at = v.ts
FROM (SELECT unnest(@device_ids::uuid[]) AS id,
             unnest(@statuses::device_status[]) AS status,
             unnest(@times::timestamptz[]) AS ts) AS v
WHERE d.id = v.id;

-- name: UpdateLastSeen :exec
UPDATE devices d SET last_seen_at = v.ts
FROM (SELECT unnest(@device_ids::uuid[]) AS id, unnest(@times::timestamptz[]) AS ts) AS v
WHERE d.id = v.id;

-- name: GetSoftwareHash :one
SELECT software_hash FROM devices WHERE id = $1;
