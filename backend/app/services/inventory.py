"""Hardware va dasturlar snapshot'larini DB'ga saqlash.

Enrollment (API) ham, MQTT worker ham shu funksiyalardan foydalanadi — mantiq bitta joyda.
"""

from datetime import datetime

import asyncpg


def component_key(c: dict) -> tuple[str, str]:
    """Komponentni tanish kaliti. Serial bo'lmasa (ba'zi RAM/GPU) — model + slot."""
    serial = (c.get("serial") or "").strip()
    return c["kind"], serial or f"{c.get('model', '')}|{c.get('slot', '')}"


async def save_hardware_snapshot(
    conn: asyncpg.Connection, device_id: str, components: list[dict], seen_at: datetime
) -> dict[str, int]:
    """Joriy komponentlarni yangilaydi: yangilarini qo'shadi, yo'qolganlariga removed_at qo'yadi.
    Qaytaradi: {"added": n, "removed": m}"""
    existing = await conn.fetch(
        """SELECT id, kind, serial, model, slot FROM hardware_components
           WHERE device_id = $1 AND removed_at IS NULL""",
        device_id,
    )
    existing_by_key = {component_key(dict(r)): r["id"] for r in existing}
    current_keys = set()
    added = 0

    for c in components:
        key = component_key(c)
        current_keys.add(key)
        if key in existing_by_key:
            await conn.execute(
                "UPDATE hardware_components SET last_seen_at = $2 WHERE id = $1",
                existing_by_key[key], seen_at,
            )
        else:
            added += 1
            await conn.execute(
                """INSERT INTO hardware_components
                       (device_id, kind, serial, model, vendor, slot, capacity_bytes, first_seen_at, last_seen_at)
                   VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)""",
                device_id, c["kind"], c.get("serial", ""), c.get("model", ""), c.get("vendor", ""),
                c.get("slot", ""), c.get("capacity_bytes") or None, seen_at,
            )

    removed_ids = [cid for key, cid in existing_by_key.items() if key not in current_keys]
    if removed_ids:
        await conn.execute(
            "UPDATE hardware_components SET removed_at = $2 WHERE id = ANY($1::bigint[])",
            removed_ids, seen_at,
        )
    return {"added": added, "removed": len(removed_ids)}


async def save_software_snapshot(
    conn: asyncpg.Connection, device_id: str, items: list[dict], software_hash: str, seen_at: datetime
) -> dict[str, int]:
    """O'rnatilgan dasturlar ro'yxatini to'liq almashtiradi va farqni tarixga yozadi."""
    old_rows = await conn.fetch("SELECT name, version FROM installed_software WHERE device_id = $1", device_id)
    old = {(r["name"], r["version"]) for r in old_rows}

    # Bir xil (name, version) ikki marta kelishi mumkin (32/64-bit registr) — dublikatni olib tashlaymiz
    unique: dict[tuple[str, str], dict] = {}
    for it in items:
        name = (it.get("name") or "").strip()
        if name:
            unique[(name, (it.get("version") or "").strip())] = it
    new = set(unique)

    installed = new - old
    removed = old - new
    # Birinchi snapshot (enrollment) — "o'rnatildi" tarixini to'ldirmaymiz
    if old:
        await conn.executemany(
            "INSERT INTO software_changes (device_id, change, name, version, detected_at) VALUES ($1, $2, $3, $4, $5)",
            [(device_id, "installed", n, v, seen_at) for n, v in installed]
            + [(device_id, "removed", n, v, seen_at) for n, v in removed],
        )

    await conn.execute("DELETE FROM installed_software WHERE device_id = $1", device_id)
    await conn.copy_records_to_table(
        "installed_software",
        columns=["device_id", "name", "version", "publisher", "installed_on"],
        records=[
            (device_id, n, v, (it.get("publisher") or "")[:256], (it.get("installed_on") or "")[:32])
            for (n, v), it in unique.items()
        ],
    )
    await conn.execute("UPDATE devices SET software_hash = $2 WHERE id = $1", device_id, software_hash)
    return {"installed": len(installed), "removed": len(removed)}
