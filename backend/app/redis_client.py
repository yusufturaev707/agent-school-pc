"""Redis ulanishi va kalit nomlari.

Redis'da saqlanadigan narsalar (hammasi "jonli", yo'qolsa ham tiklanadi):
    hb:{device_id}        -> oxirgi heartbeat vaqti (TTL = heartbeat_timeout)
    status:{device_id}    -> joriy holat: online | offline | no_connection
    last_seen  (ZSET)     -> score = oxirgi heartbeat unix vaqti, member = device_id
                             (sweeper eskirganlarni shu yerdan topadi)
    channel "device_status" -> holat o'zgarganda WebSocket uchun pub/sub xabar
    list "outgoing_commands" -> API qo'ygan buyruqlar, worker MQTT'ga yuboradi
"""

import redis.asyncio as redis

from app.config import get_settings

STATUS_CHANNEL = "device_status"
LAST_SEEN_ZSET = "last_seen"
COMMANDS_QUEUE = "outgoing_commands"


def hb_key(device_id: str) -> str:
    return f"hb:{device_id}"


def status_key(device_id: str) -> str:
    return f"status:{device_id}"


_client: redis.Redis | None = None


def get_redis() -> redis.Redis:
    global _client
    if _client is None:
        _client = redis.from_url(get_settings().redis_url, decode_responses=True)
    return _client


async def close() -> None:
    global _client
    if _client is not None:
        await _client.aclose()
        _client = None
