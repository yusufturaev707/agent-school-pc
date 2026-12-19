"""PostgreSQL ulanish puli (asyncpg).

ORM ishlatmaymiz: so'rovlar oddiy SQL — statistika so'rovlari murakkab va
TimescaleDB funksiyalari (time_bucket) bilan ishlaydi, SQL'da o'qish osonroq.
Parametrlar har doim $1, $2 ... orqali uzatiladi (SQL injection bo'lmaydi).
"""

import json

import asyncpg

_pool: asyncpg.Pool | None = None


async def _init_connection(conn: asyncpg.Connection) -> None:
    # JSONB ustunlarini avtomatik dict <-> JSON qilib o'girish
    await conn.set_type_codec("jsonb", encoder=json.dumps, decoder=json.loads, schema="pg_catalog")


async def connect(dsn: str, min_size: int = 2, max_size: int = 20) -> asyncpg.Pool:
    global _pool
    _pool = await asyncpg.create_pool(dsn, min_size=min_size, max_size=max_size, init=_init_connection)
    return _pool


async def close() -> None:
    global _pool
    if _pool is not None:
        await _pool.close()
        _pool = None


def pool() -> asyncpg.Pool:
    if _pool is None:
        raise RuntimeError("DB pool hali ochilmagan — db.connect() chaqirilmagan")
    return _pool
