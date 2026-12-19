"""Agent va installer chaqiradigan endpoint'lar.

Installer (enrollment) bosqichi — `X-Enroll-Token` header bilan:
    GET  /api/agent/regions
    GET  /api/agent/regions/{id}/districts
    GET  /api/agent/districts/{id}/schools
    POST /api/agent/enroll

Ishlayotgan agent — `Authorization: Bearer <device_token>` bilan:
    GET  /api/agent/update-manifest
    POST /api/agent/uninstall
"""

from datetime import UTC, datetime
from typing import Literal

from fastapi import APIRouter, Depends, HTTPException, Response, status
from pydantic import BaseModel, Field

from app import db
from app.config import get_settings
from app.deps import AgentDeviceDep, require_enroll_token
from app.security import (
    ca_cert_pem,
    command_public_key_b64,
    hash_token,
    new_device_token,
    sign_device_csr,
)
from app.services.inventory import save_hardware_snapshot
from app.services.rollout import is_eligible

router = APIRouter(prefix="/api/agent", tags=["agent"])
enroll_only = [Depends(require_enroll_token)]


# ---------------------------------------------------------------- ierarxiya (installer tanlovi)


@router.get("/regions", dependencies=enroll_only)
async def list_regions():
    rows = await db.pool().fetch("SELECT id, name FROM regions ORDER BY name")
    return [dict(r) for r in rows]


@router.get("/regions/{region_id}/districts", dependencies=enroll_only)
async def list_districts(region_id: int):
    rows = await db.pool().fetch("SELECT id, name FROM districts WHERE region_id = $1 ORDER BY name", region_id)
    return [dict(r) for r in rows]


@router.get("/districts/{district_id}/schools", dependencies=enroll_only)
async def list_schools(district_id: int):
    rows = await db.pool().fetch("SELECT id, name FROM schools WHERE district_id = $1 ORDER BY name", district_id)
    return [dict(r) for r in rows]


# ---------------------------------------------------------------- enrollment


class HardwareComponent(BaseModel):
    kind: Literal["cpu", "motherboard", "ram", "disk", "gpu", "nic"]
    serial: str = Field("", max_length=256)
    model: str = Field("", max_length=256)
    vendor: str = Field("", max_length=256)
    slot: str = Field("", max_length=128)
    capacity_bytes: int | None = None


class EnrollIn(BaseModel):
    school_id: int
    hostname: str = Field(max_length=255)
    os: Literal["windows", "linux", "macos"]
    os_version: str = Field("", max_length=255)
    agent_version: str = Field(max_length=32)
    csr_pem: str = Field(max_length=8192)
    hardware: list[HardwareComponent] = Field(max_length=200)


class EnrollOut(BaseModel):
    device_id: str
    device_token: str          # agent buni DPAPI/Keychain/0600 faylda saqlaydi
    topic_prefix: str          # schools/{region}/{district}/{school}/{device_id}
    mqtt_url: str
    cert_pem: str              # mTLS uchun device sertifikati
    ca_pem: str                # broker sertifikatini tekshirish uchun
    command_public_key: str    # server buyruqlari imzosini tekshirish uchun
    heartbeat_interval_sec: int


@router.post("/enroll", response_model=EnrollOut, dependencies=enroll_only)
async def enroll(body: EnrollIn):
    settings = get_settings()
    pool = db.pool()
    school = await pool.fetchrow(
        """SELECT s.id, s.code AS school_code, d.id AS district_id, d.code AS district_code,
                  r.id AS region_id, r.code AS region_code
           FROM schools s JOIN districts d ON d.id = s.district_id JOIN regions r ON r.id = d.region_id
           WHERE s.id = $1""",
        body.school_id,
    )
    if school is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, "Maktab topilmadi")

    token = new_device_token()
    now = datetime.now(UTC)

    async with pool.acquire() as conn, conn.transaction():
        device_id = str(
            await conn.fetchval(
                """INSERT INTO devices (school_id, district_id, region_id, hostname, os, os_version,
                                        agent_version, token_hash)
                   VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id""",
                school["id"], school["district_id"], school["region_id"], body.hostname,
                body.os, body.os_version, body.agent_version, hash_token(token),
            )
        )
        try:
            cert_pem, fingerprint = sign_device_csr(body.csr_pem, device_id)
        except ValueError as e:
            raise HTTPException(status.HTTP_400_BAD_REQUEST, f"CSR noto'g'ri: {e}") from e
        await conn.execute("UPDATE devices SET cert_fingerprint = $2 WHERE id = $1", device_id, fingerprint)

        # Installer paytidagi hardware — keyingi taqqoslashlar uchun "asl holat"
        await save_hardware_snapshot(conn, device_id, [c.model_dump() for c in body.hardware], now)

    topic_prefix = (
        f"schools/{school['region_code']}/{school['district_code']}/{school['school_code']}/{device_id}"
    )
    return EnrollOut(
        device_id=device_id,
        device_token=token,
        topic_prefix=topic_prefix,
        mqtt_url=settings.public_mqtt_url,
        cert_pem=cert_pem,
        ca_pem=ca_cert_pem(),
        command_public_key=command_public_key_b64(),
        heartbeat_interval_sec=settings.heartbeat_interval_sec,
    )


# ---------------------------------------------------------------- auto-update


class ManifestOut(BaseModel):
    version: str
    platform: str
    url: str
    sha256: str
    size_bytes: int
    signature: str   # Ed25519 (release kaliti) — agent va Guardian tekshiradi


@router.get("/update-manifest", response_model=ManifestOut, responses={204: {"description": "Yangilanish yo'q"}})
async def update_manifest(device: AgentDeviceDep, platform: str, channel: str = "stable"):
    releases = await db.pool().fetch(
        """SELECT * FROM agent_releases WHERE platform = $1 AND channel = $2 AND rollout_percent > 0
           ORDER BY created_at DESC LIMIT 5""",
        platform, channel,
    )
    for rel in releases:
        if is_eligible(device, dict(rel)):
            return ManifestOut(**{k: rel[k] for k in ManifestOut.model_fields})
    return Response(status_code=status.HTTP_204_NO_CONTENT)


# ---------------------------------------------------------------- boshqariladigan o'chirish


class UninstallIn(BaseModel):
    nonce: str = Field(max_length=64)


@router.post("/uninstall")
async def confirm_uninstall(body: UninstallIn, device: AgentDeviceDep):
    """Uninstaller kodni ishlatishdan oldin chaqiradi: kod bir martalik bo'lishini shu ta'minlaydi."""
    async with db.pool().acquire() as conn, conn.transaction():
        code = await conn.fetchrow(
            "SELECT * FROM uninstall_codes WHERE nonce = $1 AND device_id = $2 FOR UPDATE",
            body.nonce, device["id"],
        )
        if code is None or code["used_at"] is not None or code["expires_at"] < datetime.now(UTC):
            raise HTTPException(status.HTTP_403_FORBIDDEN, "Kod yaroqsiz, ishlatilgan yoki muddati o'tgan")
        await conn.execute("UPDATE uninstall_codes SET used_at = now() WHERE nonce = $1", body.nonce)
        await conn.execute(
            "UPDATE devices SET uninstalled_at = now(), status = 'offline', status_changed_at = now() WHERE id = $1",
            device["id"],
        )
    return {"ok": True}
