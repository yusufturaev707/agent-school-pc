"""Ierarxik statistika: Respublika -> Viloyat -> Tuman -> Maktab.

Har bir endpoint `?level=...&id=...&from=...&to=...` qabul qiladi.
`level/id` berilmasa — foydalanuvchining o'z doirasi.
"""

from datetime import datetime
from typing import Annotated

from fastapi import APIRouter, Query

from app import db
from app.deps import ScopeDep
from app.scope import CHILD_LEVEL, LEVEL_COLUMN
from app.timeutil import check_range

router = APIRouter(prefix="/api/stats", tags=["stats"])

FromQ = Annotated[datetime, Query(alias="from")]
ToQ = Annotated[datetime, Query(alias="to")]

CHILD_TABLE = {"region": "regions", "district": "districts", "school": "schools"}
PARENT_COLUMN = {"region": None, "district": "region_id", "school": "district_id"}

METRICS = ("total", "online", "offline", "no_connection", "broken", "active", "uptime_seconds", "device_days", "alerts")


@router.get("/summary")
async def summary(scope: ScopeDep, from_: FromQ, to: ToQ):
    """Kompyuterlar holati + davr ko'rsatkichlari, umumiy va har bir bola tugun bo'yicha.

    total/online/offline/no_connection/broken — HOZIRGI holat
    active          — davrda kamida bir marta yoqilgan kompyuterlar
    uptime_seconds  — davrdagi jami yoniq vaqt
    device_days     — "kompyuter x kun" juftliklari soni (o'rtacha = uptime_seconds / device_days)
    alerts          — davrdagi hardware/tamper ogohlantirishlari
    """
    start, end = check_range(from_, to, max_days=400)
    child = CHILD_LEVEL.get(scope.level)
    child_col = f"dv.{LEVEL_COLUMN[child]}" if child else "0"

    where, params = scope.sql("dv", 3)
    rows = await db.pool().fetch(
        f"""
        WITH dev AS (
            SELECT dv.id, {child_col} AS child_id, dv.status, dv.condition
            FROM devices dv
            WHERE {where} AND dv.uninstalled_at IS NULL
        ),
        up AS (
            SELECT u.device_id, count(*) AS days, sum(u.seconds) AS seconds
            FROM uptime_daily u JOIN dev ON dev.id = u.device_id
            WHERE u.day >= $1 AND u.day < $2
            GROUP BY u.device_id
        ),
        al AS (
            SELECT a.device_id, count(*) AS n
            FROM device_alerts a JOIN dev ON dev.id = a.device_id
            WHERE a.occurred_at >= $1 AND a.occurred_at < $2 AND a.category IN ('hardware', 'tamper')
            GROUP BY a.device_id
        )
        SELECT dev.child_id,
               count(*)                                           AS total,
               count(*) FILTER (WHERE dev.status = 'online')        AS online,
               count(*) FILTER (WHERE dev.status = 'offline')       AS offline,
               count(*) FILTER (WHERE dev.status = 'no_connection') AS no_connection,
               count(*) FILTER (WHERE dev.condition = 'broken')     AS broken,
               count(up.device_id)                                AS active,
               coalesce(sum(up.seconds), 0)::bigint               AS uptime_seconds,
               coalesce(sum(up.days), 0)::bigint                  AS device_days,
               coalesce(sum(al.n), 0)::bigint                     AS alerts
        FROM dev
        LEFT JOIN up ON up.device_id = dev.id
        LEFT JOIN al ON al.device_id = dev.id
        GROUP BY dev.child_id
        """,
        start, end, *params,
    )
    by_child = {r["child_id"]: dict(r) for r in rows}

    totals = {m: sum(r[m] for r in by_child.values()) for m in METRICS}
    result = {"level": scope.level, "id": scope.id, "totals": _with_derived(totals), "children": []}

    if child:
        # Kompyuteri yo'q bolalar ham ro'yxatda ko'rinsin (nollar bilan)
        table, parent_col = CHILD_TABLE[child], PARENT_COLUMN[child]
        if parent_col:
            names = await db.pool().fetch(
                f"SELECT id, name FROM {table} WHERE {parent_col} = $1 ORDER BY name", scope.id
            )
        else:
            names = await db.pool().fetch(f"SELECT id, name FROM {table} ORDER BY name")
        empty = dict.fromkeys(METRICS, 0)
        result["child_level"] = child
        result["children"] = [
            {"id": n["id"], "name": n["name"], **_with_derived({**empty, **by_child.get(n["id"], {})})}
            for n in names
        ]
    return result


def _with_derived(m: dict) -> dict:
    """Foizlar va o'rtacha qiymatlarni qo'shadi."""
    m = {k: m[k] for k in METRICS}
    total = m["total"] or 1
    m["percent"] = {
        k: round(m[k] * 100 / total, 1) for k in ("online", "offline", "no_connection", "broken", "active")
    }
    m["inactive"] = m["total"] - m["active"]
    m["avg_uptime_seconds_per_day"] = m["uptime_seconds"] // m["device_days"] if m["device_days"] else 0
    return m


@router.get("/top-apps")
async def top_apps(scope: ScopeDep, from_: FromQ, to: ToQ, limit: Annotated[int, Query(le=100)] = 20):
    """Eng ko'p ishlatilgan dasturlar reytingi."""
    start, end = check_range(from_, to, max_days=400)
    where, params = scope.sql("dv", 4)
    rows = await db.pool().fetch(
        f"""SELECT a.app_name,
                   sum(a.seconds)::bigint       AS seconds,
                   count(DISTINCT a.device_id)  AS devices
            FROM app_usage_daily a JOIN devices dv ON dv.id = a.device_id
            WHERE a.day >= $1 AND a.day < $2 AND {where}
            GROUP BY a.app_name
            ORDER BY seconds DESC
            LIMIT $3""",
        start, end, limit, *params,
    )
    return [dict(r) for r in rows]


@router.get("/alerts")
async def alerts(scope: ScopeDep, from_: FromQ, to: ToQ, only_open: bool = False):
    """Hardware o'zgarishi / tamper ogohlantirishlari hisoboti."""
    start, end = check_range(from_, to, max_days=400)
    where, params = scope.sql("a", 3)
    open_sql = "AND a.resolved_at IS NULL" if only_open else ""
    pool = db.pool()
    by_kind = await pool.fetch(
        f"""SELECT a.category, a.kind, count(*) AS n FROM device_alerts a
            WHERE a.occurred_at >= $1 AND a.occurred_at < $2 AND {where} {open_sql}
            GROUP BY a.category, a.kind ORDER BY n DESC""",
        start, end, *params,
    )
    latest = await pool.fetch(
        f"""SELECT a.id, a.device_id, dv.hostname, s.name AS school_name, a.category, a.kind,
                   a.details, a.occurred_at, a.resolved_at
            FROM device_alerts a
            JOIN devices dv ON dv.id = a.device_id
            JOIN schools s ON s.id = a.school_id
            WHERE a.occurred_at >= $1 AND a.occurred_at < $2 AND {where} {open_sql}
            ORDER BY a.occurred_at DESC LIMIT 200""",
        start, end, *params,
    )
    return {"by_kind": [dict(r) for r in by_kind], "latest": [dict(r) for r in latest]}


@router.get("/agent-versions")
async def agent_versions(scope: ScopeDep, from_: FromQ, to: ToQ):
    """Agent versiyalari taqsimoti, update natijalari va rollback tarixi."""
    start, end = check_range(from_, to, max_days=400)
    pool = db.pool()

    where, params = scope.sql("dv", 1)
    versions = await pool.fetch(
        f"""SELECT coalesce(dv.agent_version, '?') AS version, count(*) AS devices
            FROM devices dv WHERE {where} AND dv.uninstalled_at IS NULL
            GROUP BY 1 ORDER BY devices DESC""",
        *params,
    )

    where, params = scope.sql("e", 3)
    results = await pool.fetch(
        f"""SELECT e.to_version, e.result, count(*) AS n FROM agent_update_events e
            WHERE e.occurred_at >= $1 AND e.occurred_at < $2 AND {where}
            GROUP BY 1, 2 ORDER BY 1 DESC, 2""",
        start, end, *params,
    )
    rollbacks = await pool.fetch(
        f"""SELECT e.device_id, dv.hostname, e.from_version, e.to_version, e.reason, e.occurred_at
            FROM agent_update_events e JOIN devices dv ON dv.id = e.device_id
            WHERE e.result = 'rolled_back' AND e.occurred_at >= $1 AND e.occurred_at < $2 AND {where}
            ORDER BY e.occurred_at DESC LIMIT 100""",
        start, end, *params,
    )
    return {
        "versions": [dict(r) for r in versions],
        "update_results": [dict(r) for r in results],
        "rollbacks": [dict(r) for r in rollbacks],
    }
