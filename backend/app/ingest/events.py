"""Agentning `events` batch'ini PostgreSQL/TimescaleDB ga yozish.

Butun batch bitta tranzaksiyada yoziladi. Faqat muvaffaqiyatli COMMIT'dan
keyin agentga ack yuboriladi — shunda hodisa yo'qolmaydi. Agar ack yo'lda
yo'qolsa, agent batch'ni qayta yuboradi va `ON CONFLICT DO NOTHING`
dublikatni jimgina tashlab yuboradi.
"""

import logging
from collections import defaultdict
from dataclasses import dataclass
from datetime import datetime

import asyncpg

from app.ingest.models import Event
from app.services.inventory import save_hardware_snapshot, save_software_snapshot

log = logging.getLogger(__name__)


@dataclass(frozen=True)
class DeviceInfo:
    id: str
    region_id: int
    district_id: int
    school_id: int
    software_hash: str | None


def _ts(value) -> datetime:
    return datetime.fromisoformat(value) if isinstance(value, str) else value


async def save_batch(conn: asyncpg.Connection, dev: DeviceInfo, events: list[Event]) -> None:
    by_type: dict[str, list[Event]] = defaultdict(list)
    for e in events:
        by_type[e.type].append(e)

    async with conn.transaction():
        if items := by_type.pop("power", None):
            await conn.executemany(
                """INSERT INTO power_events (time, device_id, kind, event_id) VALUES ($1, $2, $3, $4)
                   ON CONFLICT DO NOTHING""",
                [(e.ts, dev.id, str(e.data.get("kind", ""))[:32], e.id) for e in items],
            )

        if items := by_type.pop("uptime", None):
            rows = []
            for e in items:
                start, end = _ts(e.data["start"]), _ts(e.data["end"])
                seconds = int((end - start).total_seconds())
                if 0 <= seconds <= 300:  # agent 5 daqiqadan katta bo'lak yubormaydi
                    rows.append((start, end, dev.id, seconds, e.id))
            await conn.executemany(
                """INSERT INTO uptime_samples (time, end_time, device_id, seconds, event_id)
                   VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING""",
                rows,
            )

        if items := by_type.pop("app_usage", None):
            await conn.executemany(
                """INSERT INTO app_usage (time, end_time, device_id, app_name, exe_path, duration_sec, event_id)
                   VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING""",
                [
                    (
                        _ts(e.data["start"]), _ts(e.data["end"]), dev.id,
                        str(e.data.get("app", "?"))[:260], str(e.data.get("path", ""))[:1024],
                        int(e.data.get("seconds", 0)), e.id,
                    )
                    for e in items
                ],
            )

        alerts = [("hardware", e) for e in by_type.pop("hardware_alert", [])]
        alerts += [("tamper", e) for e in by_type.pop("tamper", [])]
        for e in by_type.get("update_status", []):
            if e.data.get("result") in ("failed", "rolled_back"):
                alerts.append(("update", e))
        if alerts:
            await conn.executemany(
                """INSERT INTO device_alerts (device_id, region_id, district_id, school_id,
                                              category, kind, details, event_id, occurred_at)
                   VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) ON CONFLICT (event_id) DO NOTHING""",
                [
                    (
                        dev.id, dev.region_id, dev.district_id, dev.school_id, category,
                        str(e.data.get("change") or e.data.get("what") or e.data.get("result") or "unknown")[:64],
                        e.data, e.id, e.ts,
                    )
                    for category, e in alerts
                ],
            )

        if items := by_type.pop("update_status", None):
            await conn.executemany(
                """INSERT INTO agent_update_events (device_id, region_id, district_id, school_id,
                                                    from_version, to_version, result, reason, event_id, occurred_at)
                   VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) ON CONFLICT (event_id) DO NOTHING""",
                [
                    (
                        dev.id, dev.region_id, dev.district_id, dev.school_id,
                        e.data.get("from_version", ""), e.data.get("to_version", ""),
                        e.data.get("result", "unknown"), str(e.data.get("reason", ""))[:500], e.id, e.ts,
                    )
                    for e in items
                ],
            )

        if items := by_type.pop("agent_log", None):
            await conn.executemany(
                """INSERT INTO agent_logs (time, device_id, level, message, attrs, event_id)
                   VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING""",
                [
                    (e.ts, dev.id, str(e.data.get("level", "ERROR"))[:10], str(e.data.get("msg", ""))[:2000],
                     e.data.get("attrs") or {}, e.id)
                    for e in items
                ],
            )

        # Snapshot'lardan faqat eng oxirgisi muhim
        if items := by_type.pop("hardware_snapshot", None):
            latest = max(items, key=lambda e: e.ts)
            await save_hardware_snapshot(conn, dev.id, latest.data.get("components", []), latest.ts)

        if items := by_type.pop("software_snapshot", None):
            latest = max(items, key=lambda e: e.ts)
            new_hash = latest.data.get("hash", "")
            if new_hash and new_hash != dev.software_hash:
                await save_software_snapshot(conn, dev.id, latest.data.get("items", []), new_hash, latest.ts)

        if items := by_type.pop("agent_status", None):
            latest = max(items, key=lambda e: e.ts).data
            await conn.execute(
                """UPDATE devices SET agent_version = coalesce($2, agent_version),
                                      os_version    = coalesce($3, os_version),
                                      hostname      = coalesce($4, hostname)
                   WHERE id = $1""",
                dev.id, latest.get("agent_version"), latest.get("os_version"), latest.get("hostname"),
            )

    for unknown in by_type:
        log.warning("Noma'lum hodisa turi: %s (device %s)", unknown, dev.id)
