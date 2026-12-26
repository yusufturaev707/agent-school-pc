-- Tashqi qurilmalar va dastur ikonkalari.

-- name: GetPeripheralsState :one
SELECT peripherals_hash, peripherals_at FROM devices WHERE id = $1;

-- name: SetPeripheralsState :exec
UPDATE devices SET peripherals_hash = @hash::text, peripherals_at = @seen_at::timestamptz WHERE id = @id;

-- name: ListPeripheralKeys :many
SELECT key, connected FROM device_peripherals WHERE device_id = $1;

-- name: UpsertPeripheral :exec
INSERT INTO device_peripherals (device_id, key, kind, name, vendor, serial, bus, usb_id, capacity_bytes, detail,
                                connected, first_seen_at, last_connected_at, connect_count)
VALUES (@device_id, @key, @kind, @name, @vendor, @serial, @bus, @usb_id, @capacity_bytes, @detail,
        TRUE, @seen_at, @seen_at, 1)
ON CONFLICT (device_id, key) DO UPDATE SET
    kind = EXCLUDED.kind, name = EXCLUDED.name, vendor = EXCLUDED.vendor, serial = EXCLUDED.serial,
    bus = EXCLUDED.bus, usb_id = EXCLUDED.usb_id, capacity_bytes = EXCLUDED.capacity_bytes, detail = EXCLUDED.detail,
    connected = TRUE,
    last_connected_at = CASE WHEN device_peripherals.connected THEN device_peripherals.last_connected_at ELSE EXCLUDED.last_connected_at END,
    connect_count = device_peripherals.connect_count + CASE WHEN device_peripherals.connected THEN 0 ELSE 1 END;

-- name: DisconnectPeripheral :exec
UPDATE device_peripherals SET connected = FALSE, last_disconnected_at = @seen_at
WHERE device_id = @device_id AND key = @key AND connected;

-- name: InsertPeripheralEvents :copyfrom
INSERT INTO peripheral_events (device_id, time, key, kind, name, action) VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListPeripherals :many
SELECT key, kind, name, vendor, serial, bus, usb_id, capacity_bytes, detail, connected,
       first_seen_at, last_connected_at, last_disconnected_at, connect_count
FROM device_peripherals
WHERE device_id = $1
ORDER BY connected DESC, kind, lower(name);

-- name: ListPeripheralEvents :many
SELECT time, key, kind, name, action
FROM peripheral_events
WHERE device_id = $1
ORDER BY time DESC
LIMIT $2;

-- ------------------------------------------------------------- ikonkalar

-- name: UpsertDeviceIcon :exec
INSERT INTO device_app_icons (device_id, key, sha256) VALUES ($1, $2, $3)
ON CONFLICT (device_id, key) DO UPDATE SET sha256 = EXCLUDED.sha256, updated_at = now()
WHERE device_app_icons.sha256 <> EXCLUDED.sha256;

-- name: ExistingIcons :many
SELECT sha256 FROM app_icons WHERE sha256 = ANY(@shas::text[]);

-- name: InsertIcon :exec
INSERT INTO app_icons (sha256, png) VALUES ($1, $2) ON CONFLICT (sha256) DO NOTHING;

-- Bir kompyuterda 5+ turli dasturga tegishli ikonka — o'rnatuvchining umumiy ikonkasi.
-- name: MarkGenericIcons :exec
UPDATE app_icons SET generic = TRUE
WHERE NOT generic AND sha256 IN (
    SELECT sha256 FROM device_app_icons WHERE device_id = $1 GROUP BY sha256 HAVING count(*) >= 5
);

-- name: GetIcon :one
SELECT png FROM app_icons WHERE sha256 = $1;

-- name: DeviceIconMap :many
SELECT d.key, d.sha256
FROM device_app_icons d
JOIN app_icons a ON a.sha256 = d.sha256
WHERE d.device_id = @device_id AND d.key = ANY(@keys::text[]) AND NOT a.generic;

-- Kalit bo'yicha eng ko'p kompyuterda uchragan ikonka (boshqaruv markazi, boshqa kompyuterlar).
-- name: GlobalIconMap :many
SELECT DISTINCT ON (t.key) t.key::text AS key, t.sha256::text AS sha256
FROM (
    SELECT d.key, d.sha256, count(*) AS n
    FROM device_app_icons d
    JOIN app_icons a ON a.sha256 = d.sha256
    WHERE d.key = ANY(@keys::text[]) AND NOT a.generic
    GROUP BY d.key, d.sha256
) t
ORDER BY t.key, t.n DESC, t.sha256;
