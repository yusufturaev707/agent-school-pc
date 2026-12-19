from datetime import UTC, datetime, timedelta

from app.services.timeline import Interval, build_timeline, merge_intervals, online_intervals, summarize


def t(h: int, m: int = 0) -> datetime:
    return datetime(2026, 3, 1, h, m, tzinfo=UTC)


def test_merge_adjacent_uptime_buckets():
    # Agent 5 daqiqalik bo'laklar yuboradi — ular bitta oraliqqa birlashishi kerak
    buckets = [Interval(t(8, m), t(8, m) + timedelta(minutes=5)) for m in range(0, 30, 5)]
    assert merge_intervals(buckets) == [Interval(t(8), t(8, 30))]


def test_online_intervals_with_initial_state():
    events = [(t(10), "no_connection"), (t(11), "online")]
    result = online_intervals(events, initial_status="online", range_start=t(9), range_end=t(12))
    assert result == [Interval(t(9), t(10)), Interval(t(11), t(12))]


def test_timeline_distinguishes_off_and_no_connection():
    """8:00-12:00 yoniq; 10:00-11:00 da internet yo'q edi; qolgan vaqt o'chiq."""
    uptime = [Interval(t(8), t(12))]
    online = [Interval(t(8), t(10)), Interval(t(11), t(12))]

    segments = build_timeline(uptime, online, range_start=t(6), range_end=t(14))
    states = [(s.start.hour, s.end.hour, s.state) for s in segments]
    assert states == [
        (6, 8, "off"),
        (8, 10, "on"),
        (10, 11, "on_no_connection"),
        (11, 12, "on"),
        (12, 14, "off"),
    ]
    totals = summarize(segments)
    assert totals == {"on": 3 * 3600, "on_no_connection": 3600, "off": 4 * 3600}


def test_heartbeat_without_uptime_counts_as_on():
    # Eng oxirgi 5 daqiqalik bo'lak hali kelmagan, lekin heartbeat bor
    segments = build_timeline([], [Interval(t(9), t(9, 3))], range_start=t(9), range_end=t(9, 3))
    assert [s.state for s in segments] == ["on"]
