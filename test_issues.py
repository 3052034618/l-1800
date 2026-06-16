"""
验证本次修复的4个问题:
1. Go版本入口正常 (需Go环境,此处略)
2. 反复更新同一对象,stats.total_objects 不增加
3. lat=0,lng=0 视为合法坐标
4. 更新到非法坐标返回错误,原位置不被破坏
"""

from location_service import LocationService, Location, NearbyQuery, NearestQuery
from spatial_index import SpatialIndex, LocationObject


def test_issue2_stats_total_not_increase_on_update():
    """问题2: 反复更新同一对象,stats.total_objects不应该增加"""
    print("\n=== 测试问题2: 反复更新统计计数 ===")
    svc = LocationService()

    loc = Location(id="car1", lat=39.9042, lng=116.4074, data={"type": "car"})
    svc.add_location(loc)

    initial_total = svc.stats().total_objects
    print(f"  添加后总数: {initial_total}")

    for i in range(10):
        loc = Location(
            id="car1",
            lat=39.9042 + (i + 1) * 0.001,
            lng=116.4074 + (i + 1) * 0.001,
            data={"type": "car", "seq": i + 1},
        )
        svc.update_location(loc)

    final_total = svc.stats().total_objects
    print(f"  更新10次后总数: {final_total}")

    assert initial_total == 1, f"初始总数应为1, got {initial_total}"
    assert final_total == 1, f"更新后总数应为1, got {final_total}"

    all_locs = svc.get_all_locations()
    assert len(all_locs) == 1, f"实际存储对象数应为1, got {len(all_locs)}"
    print(f"  实际存储的对象数: {len(all_locs)}")

    svc.delete_location("car1")
    after_delete = svc.stats().total_objects
    assert after_delete == 0, f"删除后总数应为0, got {after_delete}"
    print(f"  删除后总数: {after_delete}")

    print("  ✅ 问题2通过!")


def test_issue3_zero_coords():
    """问题3: lat=0,lng=0 应该视为合法坐标"""
    print("\n=== 测试问题3: (0,0)合法坐标 ===")
    svc = LocationService()

    svc.add_location(Location(id="p1", lat=0, lng=0))
    svc.add_location(Location(id="p2", lat=0.001, lng=0.001))
    svc.add_location(Location(id="p3", lat=39.9, lng=116.4))

    q = NearbyQuery(lat=0, lng=0, radius_km=10.0, limit=10)
    result = svc.query_nearby(q)
    print(f"  在(0,0)附近10km查询到: {result.total} 个结果")
    assert result.total >= 2, f"应至少查到2个, got {result.total}"

    found_ids = [r.location.id for r in result.results]
    assert "p1" in found_ids, "应找到p1"
    assert "p2" in found_ids, "应找到p2"
    assert "p3" not in found_ids, "不应找到p3"

    nn = NearestQuery(lat=0, lng=0, k=3)
    nn_results = svc.query_nearest(nn)
    print(f"  在(0,0)查询最近3个邻居: {len(nn_results)} 个")
    assert len(nn_results) >= 2, f"应至少2个结果"
    assert nn_results[0].location.id == "p1", "最近的应该是p1"

    print("  ✅ 问题3通过!")


def test_issue4_invalid_update_not_destroy_original():
    """问题4: 更新到非法坐标返回错误,原位置不被破坏"""
    print("\n=== 测试问题4: 非法坐标更新 ===")
    svc = LocationService()

    svc.add_location(Location(id="obj1", lat=39.9042, lng=116.4074))
    original = svc.get_location("obj1")
    print(f"  原位置: ({original.lat}, {original.lng})")

    try:
        svc.update_location(Location(id="obj1", lat=100, lng=116.4))
        assert False, "lat=100应该抛出错误"
    except ValueError as e:
        print(f"  lat=100 正确返回错误: {e}")

    current = svc.get_location("obj1")
    assert current.lat == original.lat, f"原位置应保留, got lat={current.lat}"
    assert current.lng == original.lng, f"原位置应保留, got lng={current.lng}"
    print(f"  更新失败后位置仍为: ({current.lat}, {current.lng})")

    try:
        svc.update_location(Location(id="obj1", lat=39.9, lng=200))
        assert False, "lng=200应该抛出错误"
    except ValueError as e:
        print(f"  lng=200 正确返回错误: {e}")

    current = svc.get_location("obj1")
    assert current.lat == original.lat, f"原位置应保留"
    print(f"  位置仍正确: ({current.lat}, {current.lng})")

    try:
        svc.update_location(Location(id="obj1", lat=-95, lng=0))
        assert False, "lat=-95应该抛出错误"
    except ValueError as e:
        print(f"  lat=-95 正确返回错误: {e}")

    try:
        svc.update_location(Location(id="obj1", lat=0, lng=-190))
        assert False, "lng=-190应该抛出错误"
    except ValueError as e:
        print(f"  lng=-190 正确返回错误: {e}")

    print("  ✅ 问题4通过!")


def test_comprehensive_update_and_delete():
    """综合: 更新10次再删除,数量全部正确"""
    print("\n=== 综合测试: 更新10次+删除 ===")
    svc = LocationService()

    for i in range(5):
        svc.add_location(Location(id=f"obj{i}", lat=39.9 + i * 0.01, lng=116.4 + i * 0.01))

    print(f"  初始添加5个, stats: {svc.stats().total_objects}")
    assert svc.stats().total_objects == 5

    for i in range(10):
        svc.update_location(
            Location(id="obj0", lat=39.9 + 0.001 * (i + 1), lng=116.4 + 0.001 * (i + 1))
        )

    print(f"  obj0更新10次后, stats: {svc.stats().total_objects}, 实际: {len(svc.get_all_locations())}")
    assert svc.stats().total_objects == 5
    assert len(svc.get_all_locations()) == 5

    svc.delete_location("obj0")
    print(f"  删除obj0后, stats: {svc.stats().total_objects}, 实际: {len(svc.get_all_locations())}")
    assert svc.stats().total_objects == 4
    assert len(svc.get_all_locations()) == 4

    print("  ✅ 综合测试通过!")


if __name__ == "__main__":
    print("=" * 50)
    print("  位置服务Bug修复验证")
    print("=" * 50)

    test_issue2_stats_total_not_increase_on_update()
    test_issue3_zero_coords()
    test_issue4_invalid_update_not_destroy_original()
    test_comprehensive_update_and_delete()

    print("\n" + "=" * 50)
    print("  所有测试通过! ✅")
    print("=" * 50)
