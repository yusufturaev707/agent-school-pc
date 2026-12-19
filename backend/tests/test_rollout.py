import uuid

from app.services.rollout import is_eligible, parse_version, rollout_bucket


def release(**kw):
    base = {"version": "1.2.0", "rollout_percent": 100, "region_ids": [], "district_ids": [], "is_paused": False}
    return {**base, **kw}


def device(**kw):
    base = {"id": uuid.uuid4(), "agent_version": "1.1.0", "region_id": 1, "district_id": 10}
    return {**base, **kw}


def test_parse_version_orders_numerically():
    assert parse_version("1.10.0") > parse_version("1.9.9")


def test_no_downgrade_or_same_version():
    assert not is_eligible(device(agent_version="1.2.0"), release())
    assert not is_eligible(device(agent_version="2.0.0"), release())


def test_region_filter_and_pause():
    assert not is_eligible(device(region_id=2), release(region_ids=[1]))
    assert is_eligible(device(region_id=1), release(region_ids=[1]))
    assert not is_eligible(device(), release(is_paused=True))


def test_percent_is_roughly_respected_and_monotonic():
    devices = [device() for _ in range(5000)]
    at10 = {d["id"] for d in devices if is_eligible(d, release(rollout_percent=10))}
    at50 = {d["id"] for d in devices if is_eligible(d, release(rollout_percent=50))}
    assert 350 < len(at10) < 650
    assert at10 <= at50  # foiz oshganda avval olganlar chiqib ketmaydi


def test_bucket_is_stable():
    assert rollout_bucket("abc", "1.0.0") == rollout_bucket("abc", "1.0.0")
