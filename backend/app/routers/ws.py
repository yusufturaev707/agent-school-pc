"""Jonli dashboard uchun WebSocket.

Worker kompyuter holati o'zgarganda Redis `device_status` kanaliga xabar
chiqaradi. API har bir ulangan brauzerga faqat uning doirasidagi (RBAC)
xabarlarni yuboradi.

Ulanish: ws://host/api/ws?token=<JWT>
Xabar:   {"device_id": "...", "status": "online", "region_id": 1, "district_id": 5, "school_id": 77, "ts": "..."}
"""

import asyncio
import json
import logging

from fastapi import APIRouter, HTTPException, WebSocket, WebSocketDisconnect

from app.deps import user_from_token
from app.redis_client import STATUS_CHANNEL, get_redis
from app.scope import CurrentUser, is_within

router = APIRouter()
log = logging.getLogger(__name__)


class Hub:
    """Ulangan brauzerlar ro'yxati. Redis'ga bitta obuna — hamma klientlarga tarqatiladi."""

    def __init__(self) -> None:
        self.clients: dict[WebSocket, CurrentUser] = {}
        self._task: asyncio.Task | None = None

    def start(self) -> None:
        self._task = asyncio.create_task(self._listen())

    async def stop(self) -> None:
        if self._task:
            self._task.cancel()

    async def _listen(self) -> None:
        while True:
            try:
                pubsub = get_redis().pubsub()
                await pubsub.subscribe(STATUS_CHANNEL)
                async for msg in pubsub.listen():
                    if msg["type"] == "message":
                        await self._broadcast(msg["data"])
            except asyncio.CancelledError:
                raise
            except Exception:
                log.exception("Redis pub/sub uzildi, 3 soniyadan keyin qayta ulanamiz")
                await asyncio.sleep(3)

    async def _broadcast(self, raw: str) -> None:
        event = json.loads(raw)
        for ws, user in list(self.clients.items()):
            if is_within(user, event, "school"):
                try:
                    await ws.send_text(raw)
                except Exception:
                    self.clients.pop(ws, None)


hub = Hub()


@router.websocket("/api/ws")
async def websocket_endpoint(ws: WebSocket, token: str):
    try:
        user = await user_from_token(token)
    except HTTPException:
        await ws.close(code=4401)
        return

    await ws.accept()
    hub.clients[ws] = user
    try:
        while True:
            await ws.receive_text()  # klientdan faqat ping keladi; uzilishni kutamiz
    except WebSocketDisconnect:
        pass
    finally:
        hub.clients.pop(ws, None)
