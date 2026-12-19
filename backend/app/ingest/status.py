"""Online / offline / "aloqa yo'q" holatini kuzatish.

Masshtab haqida: 500 000 kompyuter x har 60 soniyada heartbeat = ~8 300 xabar/s.
Shuning uchun heartbeat PostgreSQL'ga YOZILMAYDI — faqat Redis'ga:
    hb:{id}     = sessiya ID, TTL = heartbeat_timeout (muddati o'tsa — heartbeat yo'q)
    last_seen   = ZSET, sweeper eskirganlarni shu yerdan topadi
    status:{id} = joriy holat
PostgreSQL'ga faqat HOLAT O'ZGARISHI (status_events) va har 15 soniyada
`devices.last_seen_at` paketlab yoziladi.
"""

import json
import logging
import time
from datetime import UTC, datetime
from typing import Protocol

import asyncpg
import redis.asyncio as redis

from app.ingest.events import DeviceInfo
from app.redis_client import LAST_SEEN_ZSET, STATUS_CHANNEL, hb_key, status_key

log = logging.getLogger(__name__)

SWEEPER_LOCK = "lock:status_sweeper"


class StatusTracker:
    def __init__(self, r: redis.Redis, timeout_sec: int) -> None:
        self.redis = r
        self.timeout = timeout_sec
        # PostgreSQL'ga keyinroq paketlab yoziladigan ma'lumotlar
        self._last_seen: dict[str, tuple[datetime, str | None]] = {}
        self._transitions: list[tuple[datetime, str, str, str]] = []  # (time, device_id, status, reason)

    # ------------------------------------------------------------ kiruvchi xabarlar

    async def on_heartbeat(self, dev: DeviceInfo, sid: str, version: str | None) -> None:
        now = time.time()
        pipe = self.redis.pipeline()
        pipe.set(hb_key(dev.id), sid or "1", ex=self.timeout)
        pipe.zadd(LAST_SEEN_ZSET, {dev.id: now})
        pipe.set(status_key(dev.id), "online", get=True)  # eski qiymatni qaytaradi
        _, _, previous = await pipe.execute()

        self._last_seen[dev.id] = (datetime.fromtimestamp(now, UTC), version)
        if previous != "online":
            await self._transition(dev, "online", "heartbeat")

    async def on_status(self, dev: DeviceInfo, status: str, reason: str, sid: str) -> None:
        if status == "online":
            await self.on_heartbeat(dev, sid, None)
            return

        if reason == "lwt" and sid:
            # Agent tez qayta ulangan bo'lsa, ESKI sessiyaning Last Will xabari kechikib keladi.
            # Joriy sessiya boshqa bo'lsa — bu xabar eskirgan, e'tiborsiz qoldiramiz.
            current_sid = await self.redis.get(hb_key(dev.id))
            if current_sid and current_sid != sid:
                return

        pipe = self.redis.pipeline()
        pipe.delete(hb_key(dev.id))
        pipe.zrem(LAST_SEEN_ZSET, dev.id)
        pipe.set(status_key(dev.id), status, get=True)
        _, _, previous = await pipe.execute()
        if previous != status:
            await self._transition(dev, status, reason)

    # ------------------------------------------------------------ sweeper

    async def sweep(self, devices: "DeviceLookup") -> int:
        """Heartbeat'i `timeout` dan beri kelmagan kompyuterlarni "aloqa yo'q" deb belgilaydi.
        Bir nechta worker bo'lsa, Redis lock tufayli faqat bittasi ishlaydi."""
        if not await self.redis.set(SWEEPER_LOCK, "1", nx=True, ex=25):
            return 0

        deadline = time.time() - self.timeout
        stale = await self.redis.zrangebyscore(LAST_SEEN_ZSET, "-inf", deadline, start=0, num=5000)
        count = 0
        for device_id in stale:
            await self.redis.zrem(LAST_SEEN_ZSET, device_id)
            previous = await self.redis.set(status_key(device_id), "no_connection", get=True)
            if previous == "online":
                dev = await devices.get(device_id)
                if dev:
                    await self._transition(dev, "no_connection", "timeout")
                    count += 1
        return count

    # ------------------------------------------------------------ PostgreSQL'ga yozish

    async def flush(self, conn: asyncpg.Connection) -> None:
        transitions, self._transitions = self._transitions, []
        last_seen, self._last_seen = self._last_seen, {}
        if not transitions and not last_seen:
            return

        try:
            await self._write(conn, transitions, last_seen)
        except Exception:
            # DB vaqtincha ishlamasa — ma'lumot yo'qolmasin, keyingi flush'da qayta urinamiz
            self._transitions = transitions + self._transitions
            self._last_seen = {**last_seen, **self._last_seen}
            raise

    @staticmethod
    async def _write(conn: asyncpg.Connection, transitions: list, last_seen: dict) -> None:
        async with conn.transaction():
            if transitions:
                await conn.executemany(
                    "INSERT INTO status_events (time, device_id, status, reason) VALUES ($1, $2, $3, $4)",
                    transitions,
                )
                # Har device uchun eng oxirgi holat
                latest: dict[str, tuple[datetime, str]] = {}
                for ts, dev_id, status, _ in transitions:
                    latest[dev_id] = (ts, status)
                await conn.execute(
                    """UPDATE devices d SET status = v.status::device_status, status_changed_at = v.ts
                       FROM unnest($1::uuid[], $2::text[], $3::timestamptz[]) AS v(id, status, ts)
                       WHERE d.id = v.id""",
                    list(latest), [s for _, s in latest.values()], [t for t, _ in latest.values()],
                )
            if last_seen:
                ids = list(last_seen)
                await conn.execute(
                    """UPDATE devices d SET last_seen_at = v.ts,
                                            agent_version = coalesce(v.version, d.agent_version)
                       FROM unnest($1::uuid[], $2::timestamptz[], $3::text[]) AS v(id, ts, version)
                       WHERE d.id = v.id""",
                    ids, [last_seen[i][0] for i in ids], [last_seen[i][1] for i in ids],
                )

    # ------------------------------------------------------------

    async def _transition(self, dev: DeviceInfo, status: str, reason: str) -> None:
        now = datetime.now(UTC)
        self._transitions.append((now, dev.id, status, reason))
        # WebSocket orqali admin panelga darhol
        await self.redis.publish(
            STATUS_CHANNEL,
            json.dumps({
                "device_id": dev.id, "status": status, "reason": reason, "ts": now.isoformat(),
                "region_id": dev.region_id, "district_id": dev.district_id, "school_id": dev.school_id,
            }),
        )


class DeviceLookup(Protocol):
    """device_id -> DeviceInfo (worker.DeviceCache amalga oshiradi)."""

    async def get(self, device_id: str) -> DeviceInfo | None: ...
