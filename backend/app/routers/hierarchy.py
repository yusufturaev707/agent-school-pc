"""Ierarxiya bo'ylab navigatsiya (admin panel breadcrumb va drill-down uchun)."""

from fastapi import APIRouter

from app import db
from app.deps import ScopeDep
from app.scope import CHILD_LEVEL

router = APIRouter(prefix="/api/hierarchy", tags=["hierarchy"])


@router.get("/node")
async def node(scope: ScopeDep):
    """Tugun haqida: nomi va yuqoriga qarab to'liq yo'l (breadcrumb)."""
    pool = db.pool()
    path = [{"level": "republic", "id": None, "name": "Respublika"}]
    if scope.level == "republic":
        return {"level": "republic", "id": None, "name": "Respublika", "path": path}

    row = None
    if scope.level == "region":
        row = await pool.fetchrow("SELECT id AS region_id, name AS region_name FROM regions WHERE id = $1", scope.id)
    elif scope.level == "district":
        row = await pool.fetchrow(
            """SELECT r.id AS region_id, r.name AS region_name, d.id AS district_id, d.name AS district_name
               FROM districts d JOIN regions r ON r.id = d.region_id WHERE d.id = $1""",
            scope.id,
        )
    else:
        row = await pool.fetchrow(
            """SELECT r.id AS region_id, r.name AS region_name, d.id AS district_id, d.name AS district_name,
                      s.id AS school_id, s.name AS school_name
               FROM schools s JOIN districts d ON d.id = s.district_id JOIN regions r ON r.id = d.region_id
               WHERE s.id = $1""",
            scope.id,
        )
    for level in ("region", "district", "school"):
        if row and f"{level}_id" in row:
            path.append({"level": level, "id": row[f"{level}_id"], "name": row[f"{level}_name"]})
    return {"level": scope.level, "id": scope.id, "name": path[-1]["name"], "path": path}


@router.get("/children")
async def children(scope: ScopeDep):
    """Tugunning bevosita bolalari: respublika -> viloyatlar, viloyat -> tumanlar ..."""
    child = CHILD_LEVEL.get(scope.level)
    pool = db.pool()
    if child == "region":
        rows = await pool.fetch("SELECT id, name FROM regions ORDER BY name")
    elif child == "district":
        rows = await pool.fetch("SELECT id, name FROM districts WHERE region_id = $1 ORDER BY name", scope.id)
    elif child == "school":
        rows = await pool.fetch("SELECT id, name FROM schools WHERE district_id = $1 ORDER BY name", scope.id)
    else:
        return {"level": None, "items": []}
    return {"level": child, "items": [dict(r) for r in rows]}
