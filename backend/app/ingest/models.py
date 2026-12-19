"""Agentdan keladigan MQTT xabarlari formati (protokol — docs/protocol.md da ham bor).

Topic: schools/{region}/{district}/{school}/{device_id}/{kind}
  kind = heartbeat  (QoS 0)  {"ts": ..., "v": "1.0.0", "sid": "<sessiya id>"}
  kind = status     (QoS 1)  {"status": "online|offline|no_connection", "reason": "...", "sid": "..."}
  kind = events     (QoS 1)  {"batch_id": "...", "events": [Event, ...]}

Server -> agent:
  devices/{device_id}/ack    {"batch_id": "..."}      — batch DB'ga yozildi, buferdan o'chirsa bo'ladi
  devices/{device_id}/cmd    "<imzolangan buyruq>"
"""

from datetime import datetime
from typing import Any, Literal
from uuid import UUID

from pydantic import BaseModel, Field

EventType = Literal[
    "power",              # data: {"kind": "boot|shutdown|sleep|wake|agent_start|agent_stop|unclean_shutdown"}
    "uptime",             # data: {"start": ts, "end": ts}
    "app_usage",          # data: {"app": "chrome.exe", "path": "...", "start": ts, "end": ts, "seconds": n}
    "hardware_snapshot",  # data: {"components": [...]}
    "hardware_alert",     # data: {"change": "removed|added|replaced", "kind": "ram", "old": {...}, "new": {...}}
    "tamper",             # data: {"what": "helper_killed|guardian_down|config_restored|...", "detail": "..."}
    "software_snapshot",  # data: {"hash": "...", "items": [{"name","version","publisher","installed_on"}]}
    "agent_status",       # data: {"agent_version","os_version","hostname"}
    "agent_log",          # data: {"level": "ERROR", "msg": "...", "attrs": {...}}
    "update_status",      # data: {"from_version","to_version","result":"installed|rolled_back|failed","reason"}
]


class Event(BaseModel):
    id: UUID
    type: str          # noma'lum turlar o'tkazib yuboriladi (eski server + yangi agent holati)
    ts: datetime
    data: dict[str, Any] = Field(default_factory=dict)


class EventBatch(BaseModel):
    batch_id: str = Field(max_length=64)
    events: list[Event] = Field(max_length=1000)


class Heartbeat(BaseModel):
    ts: int | None = None
    v: str | None = None
    sid: str = ""


class StatusMessage(BaseModel):
    status: Literal["online", "offline", "no_connection"]
    reason: str = ""
    sid: str = ""
