"""Ierarxik ko'rinish doirasi (scope) va RBAC.

Har bir so'rov "qaysi daraja, qaysi ID" bo'yicha ishlaydi:
    Scope("republic")        -> butun respublika
    Scope("region", 3)       -> 3-viloyat
    Scope("district", 41)    -> 41-tuman
    Scope("school", 1205)    -> 1205-maktab

Foydalanuvchi faqat o'z doirasidagi yoki undan pastdagi tugunlarni ko'ra oladi:
tuman admini o'z tumanini va uning maktablarini ko'radi, qo'shni tumanni — yo'q.
"""

from dataclasses import dataclass
from typing import Literal

import asyncpg

Level = Literal["republic", "region", "district", "school"]

LEVEL_RANK: dict[str, int] = {"republic": 0, "region": 1, "district": 2, "school": 3}

# devices / device_alerts jadvallaridagi mos ustun. Ustun nomi faqat shu
# lug'atdan olinadi — foydalanuvchi kiritgan matn SQL'ga tushmaydi.
LEVEL_COLUMN: dict[str, str] = {"region": "region_id", "district": "district_id", "school": "school_id"}

# Har daraja uchun "bolalar" jadvali (drill-down statistikasi uchun)
CHILD_LEVEL: dict[str, str] = {"republic": "region", "region": "district", "district": "school"}


@dataclass(frozen=True)
class Scope:
    level: Level
    id: int | None = None

    def sql(self, alias: str, param_index: int) -> tuple[str, list]:
        """WHERE uchun shart va parametrlar.

        >>> Scope("district", 41).sql("d", 3)
        ('d.district_id = $3', [41])
        """
        if self.level == "republic":
            return "TRUE", []
        return f"{alias}.{LEVEL_COLUMN[self.level]} = ${param_index}", [self.id]


@dataclass(frozen=True)
class CurrentUser:
    id: int
    username: str
    full_name: str
    role: Level
    region_id: int | None
    district_id: int | None
    school_id: int | None

    @property
    def scope(self) -> Scope:
        if self.role == "republic":
            return Scope("republic")
        return Scope(self.role, getattr(self, LEVEL_COLUMN[self.role]))


async def node_path(conn: asyncpg.Pool | asyncpg.Connection, scope: Scope) -> dict[str, int | None] | None:
    """Tugunning to'liq yo'lini topadi: {region_id, district_id, school_id}.
    Tugun mavjud bo'lmasa None."""
    if scope.level == "republic":
        return {"region_id": None, "district_id": None, "school_id": None}
    if scope.level == "region":
        row = await conn.fetchrow("SELECT id AS region_id FROM regions WHERE id = $1", scope.id)
        return {"region_id": row["region_id"], "district_id": None, "school_id": None} if row else None
    if scope.level == "district":
        row = await conn.fetchrow(
            "SELECT region_id, id AS district_id FROM districts WHERE id = $1", scope.id
        )
        return {**dict(row), "school_id": None} if row else None
    row = await conn.fetchrow(
        """SELECT d.region_id, s.district_id, s.id AS school_id
           FROM schools s JOIN districts d ON d.id = s.district_id
           WHERE s.id = $1""",
        scope.id,
    )
    return dict(row) if row else None


def is_within(user: CurrentUser, path: dict[str, int | None], level: Level) -> bool:
    """`path` (node_path natijasi) foydalanuvchi doirasi ichidami?"""
    if user.role == "republic":
        return True
    if LEVEL_RANK[level] < LEVEL_RANK[user.role]:
        return False  # tuman admini viloyat statistikasini ko'ra olmaydi
    column = LEVEL_COLUMN[user.role]
    return path.get(column) == getattr(user, column)
