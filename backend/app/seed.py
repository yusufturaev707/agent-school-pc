"""Boshlang'ich ma'lumotlar:  python -m app.seed --admin-password <parol>

Viloyatlar ro'yxati va namunaviy tuman/maktablarni hamda respublika
darajasidagi `admin` foydalanuvchini yaratadi. Haqiqiy tuman va maktablar
ro'yxati production'da rasmiy manbadan (CSV) import qilinishi kerak —
`--schools-csv` parametri shu uchun.

CSV formati (sarlavha bilan):
    region_code,district_code,district_name,school_code,school_name
"""

import argparse
import asyncio
import csv

import asyncpg

from app.config import get_settings
from app.security import hash_password

REGIONS = [
    ("qr", "Qoraqalpog'iston Respublikasi"),
    ("andijon", "Andijon viloyati"),
    ("buxoro", "Buxoro viloyati"),
    ("jizzax", "Jizzax viloyati"),
    ("qashqadaryo", "Qashqadaryo viloyati"),
    ("navoiy", "Navoiy viloyati"),
    ("namangan", "Namangan viloyati"),
    ("samarqand", "Samarqand viloyati"),
    ("surxondaryo", "Surxondaryo viloyati"),
    ("sirdaryo", "Sirdaryo viloyati"),
    ("toshvil", "Toshkent viloyati"),
    ("fargona", "Farg'ona viloyati"),
    ("xorazm", "Xorazm viloyati"),
    ("toshkent", "Toshkent shahri"),
]


async def seed(admin_password: str, schools_csv: str | None) -> None:
    conn = await asyncpg.connect(get_settings().database_url)
    try:
        async with conn.transaction():
            await conn.executemany(
                "INSERT INTO regions (code, name) VALUES ($1, $2) ON CONFLICT (code) DO NOTHING", REGIONS
            )
            if schools_csv:
                await import_csv(conn, schools_csv)
            else:
                await demo_schools(conn)

            await conn.execute(
                """INSERT INTO users (username, password_hash, full_name, role)
                   VALUES ('admin', $1, 'Respublika administratori', 'republic')
                   ON CONFLICT (username) DO NOTHING""",
                hash_password(admin_password),
            )
    finally:
        await conn.close()


async def demo_schools(conn: asyncpg.Connection) -> None:
    """Har viloyatga 2 ta tuman, har tumanga 3 ta maktab (sinov uchun)."""
    for region_id, code in await conn.fetch("SELECT id, code FROM regions"):
        for d in (1, 2):
            district_id = await conn.fetchval(
                """INSERT INTO districts (region_id, code, name) VALUES ($1, $2, $3)
                   ON CONFLICT (region_id, code) DO UPDATE SET name = EXCLUDED.name RETURNING id""",
                region_id, f"t{d}", f"{code.capitalize()} {d}-tuman",
            )
            for s in (1, 2, 3):
                await conn.execute(
                    """INSERT INTO schools (district_id, code, name) VALUES ($1, $2, $3)
                       ON CONFLICT (district_id, code) DO NOTHING""",
                    district_id, f"m{s}", f"{s}-son umumta'lim maktabi",
                )


async def import_csv(conn: asyncpg.Connection, path: str) -> None:
    regions = {r["code"]: r["id"] for r in await conn.fetch("SELECT id, code FROM regions")}
    with open(path, encoding="utf-8-sig", newline="") as f:
        for row in csv.DictReader(f):
            district_id = await conn.fetchval(
                """INSERT INTO districts (region_id, code, name) VALUES ($1, $2, $3)
                   ON CONFLICT (region_id, code) DO UPDATE SET name = EXCLUDED.name RETURNING id""",
                regions[row["region_code"]], row["district_code"], row["district_name"],
            )
            await conn.execute(
                """INSERT INTO schools (district_id, code, name) VALUES ($1, $2, $3)
                   ON CONFLICT (district_id, code) DO UPDATE SET name = EXCLUDED.name""",
                district_id, row["school_code"], row["school_name"],
            )


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("--admin-password", required=True)
    p.add_argument("--schools-csv")
    args = p.parse_args()
    asyncio.run(seed(args.admin_password, args.schools_csv))
    print("Seed tayyor. Login: admin")
