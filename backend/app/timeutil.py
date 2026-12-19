"""Vaqt bilan ishlash. DB'da hamma narsa TIMESTAMPTZ (UTC), ko'rsatish — Toshkent vaqti."""

from datetime import datetime
from zoneinfo import ZoneInfo

from fastapi import HTTPException, status

LOCAL_TZ = ZoneInfo("Asia/Tashkent")
LOCAL_TZ_NAME = "Asia/Tashkent"


def aware(dt: datetime) -> datetime:
    """Vaqt zonasiz kelgan vaqtni Toshkent vaqti deb qabul qiladi."""
    return dt if dt.tzinfo else dt.replace(tzinfo=LOCAL_TZ)


def check_range(start: datetime, end: datetime, max_days: int | None = None) -> tuple[datetime, datetime]:
    start, end = aware(start), aware(end)
    if end <= start:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "`to` `from` dan katta bo'lishi kerak")
    if max_days is not None and (end - start).days > max_days:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, f"Oraliq {max_days} kundan oshmasin")
    return start, end
