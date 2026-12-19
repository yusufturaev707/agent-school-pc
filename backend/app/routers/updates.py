"""Agent relizlari va staged rollout boshqaruvi (faqat respublika admini).

CI/CD yangi versiyani yig'ib, Ed25519 bilan imzolab, shu API orqali ro'yxatga
qo'yadi (rollout_percent = 0). Admin panelda foiz bosqichma-bosqich oshiriladi:
1% (canary) -> 10% -> 50% -> 100%.
"""

from typing import Annotated

from fastapi import APIRouter, Depends, HTTPException, status
from pydantic import BaseModel, Field

from app import db
from app.deps import UserDep, get_current_user
from app.scope import CurrentUser

router = APIRouter(prefix="/api/updates", tags=["updates"])


def require_republic(user: Annotated[CurrentUser, Depends(get_current_user)]) -> CurrentUser:
    if user.role != "republic":
        raise HTTPException(status.HTTP_403_FORBIDDEN, "Faqat respublika darajasidagi admin uchun")
    return user


AdminDep = Annotated[CurrentUser, Depends(require_republic)]


class ReleaseIn(BaseModel):
    version: str = Field(pattern=r"^\d+\.\d+\.\d+$")
    platform: str = Field(pattern=r"^(windows|linux|darwin)-(amd64|arm64|386)$")
    channel: str = "stable"
    url: str
    sha256: str = Field(pattern=r"^[0-9a-f]{64}$")
    size_bytes: int
    signature: str


class RolloutIn(BaseModel):
    rollout_percent: int = Field(ge=0, le=100)
    region_ids: list[int] = []
    district_ids: list[int] = []
    is_paused: bool = False


@router.get("/releases")
async def list_releases(_: UserDep):
    rows = await db.pool().fetch(
        """SELECT r.*,
                  (SELECT count(*) FROM devices dv
                   WHERE dv.agent_version = r.version AND dv.uninstalled_at IS NULL) AS installed_devices
           FROM agent_releases r ORDER BY r.created_at DESC LIMIT 100"""
    )
    return [dict(r) for r in rows]


@router.post("/releases", status_code=status.HTTP_201_CREATED)
async def create_release(body: ReleaseIn, _: AdminDep):
    release_id = await db.pool().fetchval(
        """INSERT INTO agent_releases (version, platform, channel, url, sha256, size_bytes, signature)
           VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id""",
        body.version, body.platform, body.channel, body.url, body.sha256, body.size_bytes, body.signature,
    )
    return {"id": release_id}


@router.put("/releases/{release_id}/rollout")
async def set_rollout(release_id: int, body: RolloutIn, _: AdminDep):
    result = await db.pool().execute(
        """UPDATE agent_releases
           SET rollout_percent = $2, region_ids = $3, district_ids = $4, is_paused = $5
           WHERE id = $1""",
        release_id, body.rollout_percent, body.region_ids, body.district_ids, body.is_paused,
    )
    if result.endswith(" 0"):
        raise HTTPException(status.HTTP_404_NOT_FOUND, "Reliz topilmadi")
    return {"ok": True}
