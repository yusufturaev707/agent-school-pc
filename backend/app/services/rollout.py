"""Staged rollout: qaysi kompyuter yangi versiyani qachon oladi.

Har bir kompyuter uchun 0..99 oralig'ida doimiy "bucket" hisoblanadi:
    bucket = sha256(device_id + version) % 100
rollout_percent = 10 bo'lsa, bucket < 10 bo'lgan kompyuterlar update oladi.
Foiz oshirilganda (1 -> 10 -> 50 -> 100) avval olganlar ro'yxatda qoladi,
yangilari qo'shiladi. Versiya ham xeshga qo'shilgani uchun har relizda
"birinchi 1%" turli kompyuterlardan iborat bo'ladi.
"""

import hashlib


def parse_version(v: str) -> tuple[int, ...]:
    """'1.10.2' -> (1, 10, 2). Noto'g'ri format -> (0,)"""
    try:
        return tuple(int(p) for p in v.strip().lstrip("v").split("."))
    except ValueError:
        return (0,)


def rollout_bucket(device_id: str, version: str) -> int:
    digest = hashlib.sha256(f"{device_id}:{version}".encode()).digest()
    return int.from_bytes(digest[:4], "big") % 100


def is_eligible(device: dict, release: dict) -> bool:
    """Kompyuter shu relizni olishi mumkinmi?"""
    if release["is_paused"]:
        return False
    if parse_version(release["version"]) <= parse_version(device.get("agent_version") or "0"):
        return False
    if release["region_ids"] and device["region_id"] not in release["region_ids"]:
        return False
    if release["district_ids"] and device["district_id"] not in release["district_ids"]:
        return False
    return rollout_bucket(str(device["id"]), release["version"]) < release["rollout_percent"]
