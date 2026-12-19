"""Kompyuter timeline'ini hisoblash (sof funksiyalar — DB'ga bog'liq emas, test qilish oson).

Kirish ma'lumotlari:
  1) uptime bo'laklari  — agent "kompyuter yoniq edi" deb yuborgan [start, end) oraliqlar.
     Ular internet yo'q paytda ham buferga yoziladi, shuning uchun ishonchli.
  2) status hodisalari  — server ko'rgan aloqa holati: online / offline / no_connection.

Natija — ketma-ket segmentlar:
  on               — yoniq va aloqa bor
  on_no_connection — yoniq, lekin aloqa yo'q edi (keyin bufer orqali bildik)
  off              — o'chiq
"""

from dataclasses import dataclass
from datetime import datetime, timedelta

# Ikki uptime bo'lagi orasidagi shu qadar uzilish "bitta oraliq" deb hisoblanadi
MERGE_GAP = timedelta(seconds=90)


@dataclass(frozen=True)
class Interval:
    start: datetime
    end: datetime


@dataclass(frozen=True)
class Segment:
    start: datetime
    end: datetime
    state: str  # on | on_no_connection | off

    @property
    def seconds(self) -> int:
        return int((self.end - self.start).total_seconds())


def merge_intervals(intervals: list[Interval], gap: timedelta = MERGE_GAP) -> list[Interval]:
    """Ustma-ust tushgan yoki yaqin oraliqlarni birlashtiradi."""
    merged: list[Interval] = []
    for iv in sorted(intervals, key=lambda i: i.start):
        if merged and iv.start - merged[-1].end <= gap:
            last = merged[-1]
            merged[-1] = Interval(last.start, max(last.end, iv.end))
        else:
            merged.append(iv)
    return merged


def online_intervals(
    status_events: list[tuple[datetime, str]],
    initial_status: str | None,
    range_start: datetime,
    range_end: datetime,
) -> list[Interval]:
    """Status hodisalaridan "aloqa bor edi" oraliqlarini quradi.

    initial_status — range_start'dan oldingi oxirgi holat (bo'lmasa None).
    """
    result: list[Interval] = []
    online_since = range_start if initial_status == "online" else None

    for ts, status in sorted(status_events):
        ts = min(max(ts, range_start), range_end)
        if status == "online" and online_since is None:
            online_since = ts
        elif status != "online" and online_since is not None:
            if ts > online_since:
                result.append(Interval(online_since, ts))
            online_since = None

    if online_since is not None and range_end > online_since:
        result.append(Interval(online_since, range_end))
    return result


def _contains(intervals: list[Interval], start: datetime, end: datetime) -> bool:
    """[start, end) bo'lak intervallardan biri ichidami? (intervallar birlashtirilgan bo'lishi shart)"""
    return any(iv.start <= start and end <= iv.end for iv in intervals)


def build_timeline(
    uptime: list[Interval],
    online: list[Interval],
    range_start: datetime,
    range_end: datetime,
) -> list[Segment]:
    on = merge_intervals([_clip(i, range_start, range_end) for i in uptime if _overlaps(i, range_start, range_end)])
    connected = merge_intervals(online, gap=timedelta(0))

    # Barcha chegaralarni yig'ib, har bir elementar bo'lak holatini aniqlaymiz.
    points = {range_start, range_end}
    for iv in on + connected:
        points.update((iv.start, iv.end))
    bounds = sorted(p for p in points if range_start <= p <= range_end)

    segments: list[Segment] = []
    for a, b in zip(bounds, bounds[1:], strict=False):
        if a >= b:
            continue
        is_on = _contains(on, a, b)
        is_connected = _contains(connected, a, b)
        if is_connected:
            # Heartbeat bor — demak yoniq (oxirgi 5 daqiqalik uptime bo'lagi hali kelmagan bo'lishi mumkin)
            state = "on"
        elif is_on:
            state = "on_no_connection"
        else:
            state = "off"

        if segments and segments[-1].state == state and segments[-1].end == a:
            segments[-1] = Segment(segments[-1].start, b, state)
        else:
            segments.append(Segment(a, b, state))
    return segments


def summarize(segments: list[Segment]) -> dict[str, int]:
    totals = {"on": 0, "on_no_connection": 0, "off": 0}
    for s in segments:
        totals[s.state] += s.seconds
    return totals


def _overlaps(iv: Interval, start: datetime, end: datetime) -> bool:
    return iv.start < end and iv.end > start


def _clip(iv: Interval, start: datetime, end: datetime) -> Interval:
    return Interval(max(iv.start, start), min(iv.end, end))
