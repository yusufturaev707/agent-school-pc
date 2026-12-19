from app.scope import CurrentUser, Scope, is_within


def user(role, **ids):
    base = {"region_id": None, "district_id": None, "school_id": None}
    return CurrentUser(id=1, username="u", full_name="", role=role, **{**base, **ids})


def test_scope_sql():
    assert Scope("republic").sql("d", 1) == ("TRUE", [])
    assert Scope("district", 41).sql("dv", 3) == ("dv.district_id = $3", [41])


def test_district_admin_sees_only_own_district():
    u = user("district", district_id=5)
    assert is_within(u, {"region_id": 1, "district_id": 5, "school_id": 77}, "school")
    assert not is_within(u, {"region_id": 1, "district_id": 6, "school_id": 78}, "school")
    # O'zidan yuqori darajani (viloyat) ko'ra olmaydi
    assert not is_within(u, {"region_id": 1, "district_id": None, "school_id": None}, "region")


def test_republic_sees_everything():
    assert is_within(user("republic"), {"region_id": 9}, "region")
