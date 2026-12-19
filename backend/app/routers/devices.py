"""Bitta kompyuter bo'yicha ma'lumotlar (detal ko'rinish) va kompyuterlar ro'yxati."""

import json
import secrets
from datetime import UTC, datetime, timedelta
from typing import Annotated, Literal

from fastapi import APIRouter, HTTPException, Query, status
from pydantic import BaseModel

from app import db
from app.config import get_settings
from app.deps import DeviceDep, ScopeDep, UserDep
from app.redis_client import COMMANDS_QUEUE, get_redis, status_key
from app.security import sign_payload
from app.services.timeline import Interval, build_timeline, online_intervals, summarize
from app.timeutil import LOCAL_TZ_NAME, check_range

router = APIRouter(prefix="/api/devices", tags=["devices"])

FromQ = Annotated[datetime, Query(alias="from")]
ToQ = Annotated[datetime, Query(alias="to")]


# ---------------------------------------------------------------- ro'yxat


@router.get("")
async def list_devices(
    scope: ScopeDep,
    status_: Annotated[Literal["online", "offline", "no_connection"] | None, Query(alias="status")] = None,
    condition: Literal["working", "broken"] | None = None,
    q: str | None = None,
    page: Annotated[int, Query(ge=1)] = 1,
    page_size: Annotated[int, Query(ge=1, le=200)] = 50,
):
    where, params = scope.sql("dv", 1)
    conditions = [where, "dv.uninstalled_at IS NULL"]
    if status_:
        params.append(status_)
        conditions.append(f"dv.status = ${len(params)}")
    if condition:
        params.append(condition)
        conditions.append(f"dv.condition = ${len(params)}")
    if q:
        params.append(f"%{q}%")
        conditions.append(f"dv.hostname ILIKE ${len(params)}")
    where_sql = " AND ".join(conditions)

    pool = db.pool()
    total = await pool.fetchval(f"SELECT count(*) FROM devices dv WHERE {where_sql}", *params)
    rows = await pool.fetch(
        f"""SELECT dv.id, dv.hostname, dv.os, dv.os_version, dv.agent_version, dv.condition, dv.status,
                   dv.last_seen_at, s.name AS school_name
            FROM devices dv JOIN schools s ON s.id = dv.school_id
            WHERE {where_sql}
            ORDER BY s.name, dv.hostname
            LIMIT {page_size} OFFSET {(page - 1) * page_size}""",
        *params,
    )
    items = [dict(r) for r in rows]

    # DB'dagi status ~30s kechikishi mumkin — sahifadagi kompyuterlar uchun Redis'dan jonli qiymat
    if items:
        live = await get_redis().mget([status_key(str(i["id"])) for i in items])
        for item, live_status in zip(items, live, strict=True):
            if live_status:
                item["status"] = live_status
    return {"items": items, "total": total, "page": page, "page_size": page_size}


# ---------------------------------------------------------------- kartochka


@router.get("/{device_id}")
async def get_device(device: DeviceDep):
    live = await get_redis().get(status_key(str(device["id"])))
    device.pop("token_hash", None)
    if live:
        device["status"] = live
    return device


class DevicePatch(BaseModel):
    condition: Literal["working", "broken"]


@router.patch("/{device_id}")
async def update_device(body: DevicePatch, device: DeviceDep):
    await db.pool().execute("UPDATE devices SET condition = $2 WHERE id = $1", device["id"], body.condition)
    return {"ok": True}


# ---------------------------------------------------------------- timeline (yoniq/o'chiq)


@router.get("/{device_id}/timeline")
async def timeline(device: DeviceDep, from_: FromQ, to: ToQ):
    """Daqiqa aniqligidagi segmentlar: on / on_no_connection / off. Oraliq <= 31 kun."""
    start, end = check_range(from_, to, max_days=31)
    end = min(end, datetime.now(UTC))  # kelajak uchun segment chizmaymiz
    if end <= start:
        return {"segments": [], "totals": summarize([]), "power_events": []}

    pool = db.pool()
    dev_id = device["id"]
    uptime_rows = await pool.fetch(
        """SELECT time, end_time FROM uptime_samples
           WHERE device_id = $1 AND time < $3 AND end_time > $2 ORDER BY time""",
        dev_id, start, end,
    )
    status_rows = await pool.fetch(
        "SELECT time, status::text FROM status_events WHERE device_id = $1 AND time >= $2 AND time < $3",
        dev_id, start, end,
    )
    initial = await pool.fetchval(
        "SELECT status::text FROM status_events WHERE device_id = $1 AND time < $2 ORDER BY time DESC LIMIT 1",
        dev_id, start,
    )
    power_rows = await pool.fetch(
        "SELECT time, kind FROM power_events WHERE device_id = $1 AND time >= $2 AND time < $3 ORDER BY time",
        dev_id, start, end,
    )

    segments = build_timeline(
        uptime=[Interval(r["time"], r["end_time"]) for r in uptime_rows],
        online=online_intervals([(r["time"], r["status"]) for r in status_rows], initial, start, end),
        range_start=start,
        range_end=end,
    )
    return {
        "segments": [{"start": s.start, "end": s.end, "state": s.state, "seconds": s.seconds} for s in segments],
        "totals": summarize(segments),
        "power_events": [dict(r) for r in power_rows],
    }


@router.get("/{device_id}/uptime")
async def uptime(device: DeviceDep, from_: FromQ, to: ToQ, bucket: Literal["hour", "day", "month"] = "day"):
    """Soat / kun / oy bo'yicha jami yoniq vaqt (soniya). Yil va oy ko'rinishlari uchun."""
    start, end = check_range(from_, to, max_days=31 if bucket == "hour" else 3660)
    pool = db.pool()
    if bucket == "hour":
        rows = await pool.fetch(
            f"""SELECT time_bucket('1 hour', time, '{LOCAL_TZ_NAME}') AS bucket, sum(seconds)::bigint AS seconds
                FROM uptime_samples WHERE device_id = $1 AND time >= $2 AND time < $3
                GROUP BY bucket ORDER BY bucket""",
            device["id"], start, end,
        )
    else:
        size = "1 day" if bucket == "day" else "1 month"
        rows = await pool.fetch(
            f"""SELECT time_bucket('{size}', day, '{LOCAL_TZ_NAME}') AS bucket, sum(seconds)::bigint AS seconds
                FROM uptime_daily WHERE device_id = $1 AND day >= $2 AND day < $3
                GROUP BY bucket ORDER BY bucket""",
            device["id"], start, end,
        )
    return [dict(r) for r in rows]


# ---------------------------------------------------------------- dasturlar ishlatilishi


@router.get("/{device_id}/usage")
async def app_usage(device: DeviceDep, from_: FromQ, to: ToQ, limit: Annotated[int, Query(le=500)] = 50):
    """Oraliqda qaysi dasturda qancha vaqt ishlangani (kamayish tartibida)."""
    start, end = check_range(from_, to, max_days=400)
    # Qisqa oraliq — xom jadval (daqiqa aniqligi), uzun — soatlik yig'indi (tez)
    if end - start <= timedelta(days=2):
        sql = """SELECT app_name, sum(duration_sec)::bigint AS seconds FROM app_usage
                 WHERE device_id = $1 AND time >= $2 AND time < $3
                 GROUP BY app_name ORDER BY seconds DESC LIMIT $4"""
    else:
        sql = """SELECT app_name, sum(seconds)::bigint AS seconds FROM app_usage_hourly
                 WHERE device_id = $1 AND hour >= $2 AND hour < $3
                 GROUP BY app_name ORDER BY seconds DESC LIMIT $4"""
    rows = await db.pool().fetch(sql, device["id"], start, end, limit)
    return [dict(r) for r in rows]


@router.get("/{device_id}/usage/sessions")
async def app_sessions(device: DeviceDep, from_: FromQ, to: ToQ):
    """Xom sessiyalar (kun ko'rinishidagi "qaysi soatda qaysi dastur" chizmasi uchun)."""
    start, end = check_range(from_, to, max_days=2)
    rows = await db.pool().fetch(
        """SELECT time AS start, end_time AS end, app_name, duration_sec FROM app_usage
           WHERE device_id = $1 AND time >= $2 AND time < $3 ORDER BY time LIMIT 5000""",
        device["id"], start, end,
    )
    return [dict(r) for r in rows]


# ---------------------------------------------------------------- o'rnatilgan dasturlar


@router.get("/{device_id}/software")
async def software(device: DeviceDep):
    rows = await db.pool().fetch(
        """SELECT name, version, publisher, installed_on FROM installed_software
           WHERE device_id = $1 ORDER BY lower(name)""",
        device["id"],
    )
    return [dict(r) for r in rows]


@router.get("/{device_id}/software/changes")
async def software_changes(device: DeviceDep, limit: Annotated[int, Query(le=1000)] = 200):
    rows = await db.pool().fetch(
        """SELECT change, name, version, detected_at FROM software_changes
           WHERE device_id = $1 ORDER BY detected_at DESC LIMIT $2""",
        device["id"], limit,
    )
    return [dict(r) for r in rows]


# ---------------------------------------------------------------- hardware va ogohlantirishlar


@router.get("/{device_id}/hardware")
async def hardware(device: DeviceDep):
    pool = db.pool()
    components = await pool.fetch(
        """SELECT kind, serial, model, vendor, slot, capacity_bytes, first_seen_at, last_seen_at, removed_at
           FROM hardware_components WHERE device_id = $1
           ORDER BY removed_at NULLS FIRST, kind, slot""",
        device["id"],
    )
    alerts = await pool.fetch(
        """SELECT id, category, kind, details, occurred_at, resolved_at FROM device_alerts
           WHERE device_id = $1 ORDER BY occurred_at DESC LIMIT 200""",
        device["id"],
    )
    return {"components": [dict(r) for r in components], "alerts": [dict(r) for r in alerts]}


@router.post("/{device_id}/alerts/{alert_id}/resolve")
async def resolve_alert(alert_id: int, device: DeviceDep, user: UserDep):
    result = await db.pool().execute(
        """UPDATE device_alerts SET resolved_at = now(), resolved_by = $3
           WHERE id = $1 AND device_id = $2 AND resolved_at IS NULL""",
        alert_id, device["id"], user.id,
    )
    if result.endswith(" 0"):
        raise HTTPException(status.HTTP_404_NOT_FOUND, "Ochiq ogohlantirish topilmadi")
    return {"ok": True}


# ---------------------------------------------------------------- boshqaruv


@router.post("/{device_id}/uninstall-code")
async def issue_uninstall_code(device: DeviceDep, user: UserDep):
    """Bir martalik, imzolangan o'chirish ruxsat kodi. Faqat respublika/viloyat admini beradi."""
    if user.role not in ("republic", "region"):
        raise HTTPException(status.HTTP_403_FORBIDDEN, "Uninstall kodi berish huquqi yo'q")

    nonce = secrets.token_urlsafe(12)
    expires = datetime.now(UTC) + timedelta(minutes=get_settings().uninstall_code_ttl_minutes)
    await db.pool().execute(
        "INSERT INTO uninstall_codes (nonce, device_id, issued_by, expires_at) VALUES ($1, $2, $3, $4)",
        nonce, device["id"], user.id, expires,
    )
    code = sign_payload({"t": "uninstall", "d": str(device["id"]), "n": nonce, "e": int(expires.timestamp())})
    return {"code": code, "expires_at": expires}


class CommandIn(BaseModel):
    command: Literal["resend_inventory", "check_update", "config_update"]
    args: dict = {}


@router.post("/{device_id}/commands")
async def send_command(body: CommandIn, device: DeviceDep):
    """Buyruq imzolanadi va Redis navbatiga qo'yiladi; worker uni MQTT orqali yuboradi."""
    if body.command == "config_update":
        allowed = {"heartbeat_interval_sec", "log_level", "update_channel"}
        if not body.args or set(body.args) - allowed:
            raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, f"Ruxsat etilgan kalitlar: {sorted(allowed)}")

    expires = datetime.now(UTC) + timedelta(minutes=10)
    signed = sign_payload({
        "t": "cmd", "d": str(device["id"]), "cmd": body.command, "args": body.args,
        "n": secrets.token_urlsafe(9), "e": int(expires.timestamp()),
    })
    await get_redis().lpush(COMMANDS_QUEUE, json.dumps({"device_id": str(device["id"]), "payload": signed}))
    return {"queued": True}
