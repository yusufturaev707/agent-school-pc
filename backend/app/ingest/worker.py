"""MQTT ingestion worker:  python -m app.ingest.worker

Vazifalari:
  1. EMQX'dan agent xabarlarini olish (shared subscription — bir nechta worker
     nusxasi yukni o'zaro bo'lishadi: `$share/ingest/...`).
  2. `events` batch'larini DB'ga yozib, agentga ack yuborish.
  3. heartbeat/status -> Redis (jonli holat), o'zgarishlar -> PostgreSQL + WebSocket.
  4. Sweeper: heartbeat'i to'xtaganlarni "aloqa yo'q" deb belgilash.
  5. API qo'ygan imzolangan buyruqlarni agentlarga yetkazish.

Tartib kafolati: bitta kompyuterning batch'lari doim BIR XIL navbatga tushadi
(device_id xeshi bo'yicha), shuning uchun ular ketma-ket qayta ishlanadi.
"""

import asyncio
import json
import logging
import os
import signal
import socket
import ssl
import sys
import time
import zlib

import aiomqtt
from pydantic import ValidationError

from app import db
from app.config import Settings, get_settings
from app.ingest.events import DeviceInfo, save_batch
from app.ingest.models import EventBatch, Heartbeat, StatusMessage
from app.ingest.status import StatusTracker
from app.redis_client import COMMANDS_QUEUE, get_redis

log = logging.getLogger("ingest")

SUBSCRIPTIONS = [
    ("$share/ingest/schools/+/+/+/+/events", 1),
    ("$share/ingest/schools/+/+/+/+/status", 1),
    ("$share/ingest/schools/+/+/+/+/heartbeat", 0),
]
SHARDS = 16
SHARD_QUEUE_SIZE = 1000


class DeviceCache:
    """device_id -> DeviceInfo. Har xabarda DB'ga bormaslik uchun 10 daqiqalik kesh."""

    TTL = 600

    def __init__(self) -> None:
        self._items: dict[str, tuple[float, DeviceInfo | None]] = {}

    async def get(self, device_id: str) -> DeviceInfo | None:
        cached = self._items.get(device_id)
        if cached and time.monotonic() - cached[0] < self.TTL:
            return cached[1]
        row = await db.pool().fetchrow(
            """SELECT id::text, region_id, district_id, school_id, software_hash
               FROM devices WHERE id = $1::uuid AND uninstalled_at IS NULL""",
            device_id,
        )
        info = DeviceInfo(**dict(row)) if row else None
        self._items[device_id] = (time.monotonic(), info)
        return info

    def invalidate(self, device_id: str) -> None:
        self._items.pop(device_id, None)


class Worker:
    def __init__(self, settings: Settings) -> None:
        self.settings = settings
        self.devices = DeviceCache()
        self.status = StatusTracker(get_redis(), settings.heartbeat_timeout_sec)
        self.shards = [asyncio.Queue(SHARD_QUEUE_SIZE) for _ in range(SHARDS)]
        self.client: aiomqtt.Client | None = None

    # ------------------------------------------------------------ MQTT ulanish

    def _mqtt_client(self) -> aiomqtt.Client:
        s = self.settings
        tls = None
        if s.mqtt_tls:
            ctx = ssl.create_default_context(cafile=s.mqtt_ca_file)
            if s.mqtt_cert_file:
                ctx.load_cert_chain(s.mqtt_cert_file, s.mqtt_key_file)
            tls = ctx
        return aiomqtt.Client(
            hostname=s.mqtt_host,
            port=s.mqtt_port,
            identifier=f"ingest-{socket.gethostname()}-{os.getpid()}",
            username=s.mqtt_username,
            password=s.mqtt_password,
            tls_context=tls,
            protocol=aiomqtt.ProtocolVersion.V5,
            keepalive=30,
        )

    async def run(self) -> None:
        async with asyncio.TaskGroup() as tg:
            for i, queue in enumerate(self.shards):
                tg.create_task(self._shard_loop(i, queue))
            tg.create_task(self._sweeper_loop())
            tg.create_task(self._flush_loop())
            tg.create_task(self._mqtt_loop())

    async def _mqtt_loop(self) -> None:
        backoff = 1
        while True:
            try:
                async with self._mqtt_client() as client:
                    self.client = client
                    for topic, qos in SUBSCRIPTIONS:
                        await client.subscribe(topic, qos=qos)
                    log.info("MQTT ulandi: %s:%s", self.settings.mqtt_host, self.settings.mqtt_port)
                    backoff = 1
                    async with asyncio.TaskGroup() as tg:
                        tg.create_task(self._command_loop(client))
                        async for message in client.messages:
                            await self._dispatch(message)
            except aiomqtt.MqttError as e:
                self.client = None
                log.warning("MQTT aloqa uzildi (%s). %s soniyadan keyin qayta ulanamiz", e, backoff)
                await asyncio.sleep(backoff)
                backoff = min(backoff * 2, 30)

    # ------------------------------------------------------------ xabarlarni tarqatish

    async def _dispatch(self, message: aiomqtt.Message) -> None:
        # schools/{region}/{district}/{school}/{device_id}/{kind}
        parts = message.topic.value.split("/")
        if len(parts) != 6:
            return
        device_id, kind = parts[4], parts[5]

        try:
            payload = json.loads(message.payload)
        except (ValueError, TypeError):
            log.warning("JSON emas: %s", message.topic.value)
            return

        if kind == "heartbeat":
            await self._handle_heartbeat(device_id, payload)
        else:
            # events va status — device bo'yicha tartibni saqlash uchun shard navbatiga
            shard = zlib.crc32(device_id.encode()) % SHARDS
            await self.shards[shard].put((device_id, kind, payload))

    async def _handle_heartbeat(self, device_id: str, payload: dict) -> None:
        dev = await self.devices.get(device_id)
        if dev is None:
            return
        try:
            hb = Heartbeat.model_validate(payload)
        except ValidationError:
            return
        await self.status.on_heartbeat(dev, hb.sid, hb.v)

    async def _shard_loop(self, index: int, queue: asyncio.Queue) -> None:
        while True:
            device_id, kind, payload = await queue.get()
            try:
                dev = await self.devices.get(device_id)
                if dev is None:
                    log.warning("Noma'lum yoki o'chirilgan device: %s", device_id)
                elif kind == "events":
                    await self._handle_events(dev, payload)
                elif kind == "status":
                    msg = StatusMessage.model_validate(payload)
                    await self.status.on_status(dev, msg.status, msg.reason, msg.sid)
            except ValidationError as e:
                log.warning("Noto'g'ri format (%s, %s): %s", device_id, kind, e.errors()[:3])
            except Exception:
                # Ack yuborilmaydi -> agent keyinroq qayta yuboradi. Hodisa yo'qolmaydi.
                log.exception("Shard %d: %s/%s xabarini qayta ishlashda xato", index, device_id, kind)
            finally:
                queue.task_done()

    async def _handle_events(self, dev: DeviceInfo, payload: dict) -> None:
        batch = EventBatch.model_validate(payload)
        async with db.pool().acquire() as conn:
            await save_batch(conn, dev, batch.events)
        if any(e.type == "software_snapshot" for e in batch.events):
            self.devices.invalidate(dev.id)  # software_hash yangilandi

        if self.client is not None:
            await self.client.publish(
                f"devices/{dev.id}/ack", json.dumps({"batch_id": batch.batch_id}), qos=1
            )

    # ------------------------------------------------------------ fon vazifalari

    async def _command_loop(self, client: aiomqtt.Client) -> None:
        """API Redis navbatiga qo'ygan imzolangan buyruqlarni agentga yuboradi."""
        r = get_redis()
        while True:
            item = await r.brpop(COMMANDS_QUEUE, timeout=5)
            if item is None:
                continue
            cmd = json.loads(item[1])
            await client.publish(f"devices/{cmd['device_id']}/cmd", cmd["payload"], qos=1)

    async def _sweeper_loop(self) -> None:
        while True:
            await asyncio.sleep(30)
            try:
                n = await self.status.sweep(self.devices)
                if n:
                    log.info("%d ta kompyuter 'aloqa yo'q' holatiga o'tdi", n)
            except Exception:
                log.exception("Sweeper xatosi")

    async def _flush_loop(self) -> None:
        while True:
            await asyncio.sleep(15)
            await self.flush()

    async def flush(self) -> None:
        try:
            async with db.pool().acquire() as conn:
                await self.status.flush(conn)
        except Exception:
            log.exception("Status flush xatosi")


async def main() -> None:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s: %(message)s")
    settings = get_settings()
    await db.connect(settings.database_url, min_size=4, max_size=SHARDS + 4)
    worker = Worker(settings)

    # Graceful shutdown: SIGTERM -> vazifalarni to'xtatib, xotiradagini DB'ga yozib chiqamiz
    task = asyncio.create_task(worker.run())
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGTERM, signal.SIGINT):
        try:
            loop.add_signal_handler(sig, task.cancel)
        except NotImplementedError:  # Windows'da add_signal_handler yo'q — Ctrl+C KeyboardInterrupt beradi
            pass
    try:
        await task
    except asyncio.CancelledError:
        log.info("To'xtatilmoqda...")
    finally:
        await worker.flush()
        await db.close()


if __name__ == "__main__":
    if sys.platform == "win32":
        # aiomqtt (paho) Windows'dagi standart Proactor loop'da ishlamaydi
        asyncio.set_event_loop_policy(asyncio.WindowsSelectorEventLoopPolicy())
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        pass
