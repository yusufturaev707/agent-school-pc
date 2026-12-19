"""FastAPI dependency'lari: joriy foydalanuvchi, scope tekshiruvi, device tokeni."""

import hmac
from typing import Annotated

import jwt
from fastapi import Depends, Header, HTTPException, Query, status
from fastapi.security import HTTPAuthorizationCredentials, HTTPBearer

from app import db
from app.config import get_settings
from app.scope import CurrentUser, Level, Scope, is_within, node_path
from app.security import decode_access_token, hash_token

_bearer = HTTPBearer(auto_error=False)


async def load_user(user_id: int) -> CurrentUser | None:
    row = await db.pool().fetchrow(
        """SELECT id, username, full_name, role::text AS role, region_id, district_id, school_id
           FROM users WHERE id = $1 AND is_active""",
        user_id,
    )
    return CurrentUser(**dict(row)) if row else None


async def user_from_token(token: str) -> CurrentUser:
    try:
        user_id = decode_access_token(token)
    except jwt.PyJWTError:
        raise HTTPException(status.HTTP_401_UNAUTHORIZED, "Token yaroqsiz yoki muddati o'tgan") from None
    user = await load_user(user_id)
    if user is None:
        raise HTTPException(status.HTTP_401_UNAUTHORIZED, "Foydalanuvchi topilmadi")
    return user


async def get_current_user(
    creds: Annotated[HTTPAuthorizationCredentials | None, Depends(_bearer)],
) -> CurrentUser:
    if creds is None:
        raise HTTPException(status.HTTP_401_UNAUTHORIZED, "Avtorizatsiya kerak")
    return await user_from_token(creds.credentials)


UserDep = Annotated[CurrentUser, Depends(get_current_user)]


async def get_scope(
    user: UserDep,
    level: Annotated[Level | None, Query()] = None,
    id: Annotated[int | None, Query()] = None,
) -> Scope:
    """`?level=district&id=41` ni o'qib, foydalanuvchiga ruxsat borligini tekshiradi.
    Parametr berilmasa — foydalanuvchining o'z doirasi."""
    if level is None:
        return user.scope
    if level != "republic" and id is None:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "id parametri kerak")

    scope = Scope(level, id if level != "republic" else None)
    path = await node_path(db.pool(), scope)
    if path is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, "Bunday tugun yo'q")
    if not is_within(user, path, level):
        raise HTTPException(status.HTTP_403_FORBIDDEN, "Bu ma'lumotni ko'rishga ruxsat yo'q")
    return scope


ScopeDep = Annotated[Scope, Depends(get_scope)]


async def get_device_for_user(device_id: str, user: UserDep) -> dict:
    """Device'ni o'qiydi va foydalanuvchi uni ko'ra olishini tekshiradi."""
    row = await db.pool().fetchrow(
        """SELECT dv.*, s.name AS school_name, d.name AS district_name, r.name AS region_name
           FROM devices dv
           JOIN schools s   ON s.id = dv.school_id
           JOIN districts d ON d.id = dv.district_id
           JOIN regions r   ON r.id = dv.region_id
           WHERE dv.id = $1::uuid""",
        device_id,
    )
    if row is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, "Kompyuter topilmadi")
    device = dict(row)
    if not is_within(user, device, "school"):
        raise HTTPException(status.HTTP_403_FORBIDDEN, "Bu kompyuterni ko'rishga ruxsat yo'q")
    return device


DeviceDep = Annotated[dict, Depends(get_device_for_user)]


# ---------------------------------------------------------------- agent tomoni


def require_enroll_token(x_enroll_token: Annotated[str, Header()]) -> None:
    """Installer so'rovlari uchun. Token installer bilan birga tarqatiladi."""
    if not hmac.compare_digest(x_enroll_token, get_settings().enroll_token):
        raise HTTPException(status.HTTP_401_UNAUTHORIZED, "Enrollment token noto'g'ri")


async def get_agent_device(
    creds: Annotated[HTTPAuthorizationCredentials | None, Depends(_bearer)],
) -> dict:
    """Agent so'rovlari: `Authorization: Bearer <device_token>`."""
    if creds is None:
        raise HTTPException(status.HTTP_401_UNAUTHORIZED, "Device token kerak")
    row = await db.pool().fetchrow(
        "SELECT * FROM devices WHERE token_hash = $1 AND uninstalled_at IS NULL",
        hash_token(creds.credentials),
    )
    if row is None:
        raise HTTPException(status.HTTP_401_UNAUTHORIZED, "Device token noto'g'ri")
    return dict(row)


AgentDeviceDep = Annotated[dict, Depends(get_agent_device)]
