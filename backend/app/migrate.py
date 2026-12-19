"""Oddiy migratsiya runner: `python -m app.migrate`

`migrations/` papkasidagi .sql fayllarni nom tartibida (001_, 002_ ...) bajaradi.
Qaysi fayl bajarilgani `schema_migrations` jadvalida saqlanadi — qayta ishga
tushirilsa faqat yangilari bajariladi. Har fayl bitta tranzaksiyada.
"""

import asyncio
from pathlib import Path

import asyncpg

from app.config import get_settings

MIGRATIONS_DIR = Path(__file__).resolve().parent.parent / "migrations"


async def migrate(dsn: str) -> list[str]:
    conn = await asyncpg.connect(dsn)
    applied_now: list[str] = []
    try:
        await conn.execute(
            """CREATE TABLE IF NOT EXISTS schema_migrations (
                   name       TEXT PRIMARY KEY,
                   applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
               )"""
        )
        done = {r["name"] for r in await conn.fetch("SELECT name FROM schema_migrations")}

        for path in sorted(MIGRATIONS_DIR.glob("*.sql")):
            if path.name in done:
                continue
            print(f"-> {path.name}")
            async with conn.transaction():
                # utf-8-sig: fayl boshida BOM bo'lsa ham to'g'ri o'qiladi
                await conn.execute(path.read_text(encoding="utf-8-sig"))
                await conn.execute("INSERT INTO schema_migrations (name) VALUES ($1)", path.name)
            applied_now.append(path.name)
    finally:
        await conn.close()
    return applied_now


if __name__ == "__main__":
    applied = asyncio.run(migrate(get_settings().database_url))
    print("Bajarildi:", ", ".join(applied) if applied else "yangi migratsiya yo'q")
