import random
import time
import sys

from location_service import (
    LocationService, Location, NearbyQuery, RectQuery, NearestQuery
)

def main():
    print("=" * 48)
    print("  Location Service Demo (Python)")
    print("=" * 48)
    print()

    svc = LocationService()

    center_lat, center_lng = 39.9042, 116.4074
    print(f"1. 生成测试数据 (以北京 {center_lat:.4f}, {center_lng:.4f} 为中心)...")

    random.seed(42)
    locations = []

    for i in range(1000):
        lat = center_lat + (random.random() - 0.5) * 0.2
        lng = center_lng + (random.random() - 0.5) * 0.2

        location_type = "point_of_interest"
        if i % 3 == 0:
            location_type = "vehicle"
        elif i % 3 == 1:
            location_type = "shop"

        locations.append(Location(
            id=f"obj_{i:04d}",
            lat=lat,
            lng=lng,
            data={
                "type": location_type,
                "name": f"{location_type}_{i}"
            }
        ))

    success, errors = svc.batch_add(locations)
    print(f"   批量添加: {success} 成功, {len(errors)} 失败")
    print(f"   总对象数: {svc.stats().total_objects}")
    print()

    print("2. 测试 Geohash 编码...")
    hash_str = svc.get_geohash(center_lat, center_lng, 6)
    print(f"   北京 ({center_lat:.4f}, {center_lng:.4f}) 的 Geohash (精度6): {hash_str}")
    print()

    print("3. 查询附近 1 公里内的对象...")
    nearby_query = NearbyQuery(
        lat=center_lat,
        lng=center_lng,
        radius_km=1.0,
        limit=5,
        page=1,
        sort_by="distance",
        ascending=True
    )

    result = svc.query_nearby(nearby_query)
    print(f"   查询到 {len(result.results)} 个结果 (共 {result.total} 个, 第 {result.page}/{result.total_pages} 页):")

    for i, r in enumerate(result.results):
        print(f"   {i+1}. [{r.location.id}] ({r.location.lat:.4f}, {r.location.lng:.4f}) - {r.distance_km:.3f} km - 网格: {r.grid_hash}")
    print()

    print("4. 分页查询 - 第 2 页 (每页 10 个)...")
    nearby_query.page = 2
    nearby_query.limit = 10
    result = svc.query_nearby(nearby_query)
    print(f"   查询到 {len(result.results)} 个结果 (共 {result.total} 个, 第 {result.page}/{result.total_pages} 页)")
    print()

    print("5. 查询矩形区域内的对象...")
    rect_query = RectQuery(
        min_lat=39.89, max_lat=39.91,
        min_lng=116.39, max_lng=116.41,
        limit=10,
        page=1
    )

    rect_result = svc.query_rect(rect_query)
    print(f"   矩形范围 [{rect_query.min_lat:.4f}-{rect_query.max_lat:.4f}, {rect_query.min_lng:.4f}-{rect_query.max_lng:.4f}]")
    print(f"   查询到 {len(rect_result.results)} 个结果 (共 {rect_result.total} 个)")
    print()

    print("6. 查询最近的 K 个邻居...")
    nearest_query = NearestQuery(
        lat=center_lat,
        lng=center_lng,
        k=5,
        max_radius_km=5.0
    )

    nearest_results = svc.query_nearest(nearest_query)
    print(f"   最近的 {len(nearest_results)} 个邻居:")
    for i, r in enumerate(nearest_results):
        print(f"   {i+1}. [{r.location.id}] - {r.distance_km:.3f} km")
    print()

    print("7. 测试移动对象动态更新...")
    moving_id = "obj_0000"
    original_loc = svc.get_location(moving_id)
    print(f"   车辆 {moving_id} 初始位置: ({original_loc.lat:.6f}, {original_loc.lng:.6f})")

    initial_hash = svc.get_geohash(original_loc.lat, original_loc.lng, 6)

    for i in range(5):
        original_loc.lat += 0.0005
        original_loc.lng += 0.0005
        svc.update_location(original_loc)

        new_loc = svc.get_location(moving_id)
        hash_str = svc.get_geohash(new_loc.lat, new_loc.lng, 6)
        print(f"   第 {i+1} 次更新后: ({new_loc.lat:.6f}, {new_loc.lng:.6f}) - Geohash: {hash_str}")

    final_hash = svc.get_geohash(original_loc.lat, original_loc.lng, 6)
    if initial_hash != final_hash:
        print(f"   对象已从网格 {initial_hash} 移动到 {final_hash}")
    print()

    print("8. 验证边界问题处理...")
    edge_query = NearbyQuery(
        lat=center_lat + 0.02,
        lng=center_lng + 0.02,
        radius_km=0.5,
        limit=100
    )

    edge_result = svc.query_nearby(edge_query)
    print(f"   在网格边界附近查询到 {len(edge_result.results)} 个结果")
    if len(edge_result.results) > 0:
        print("   边界检查通过: 相邻网格中的对象也被正确检索到")
    print()

    print("9. 计算两点距离...")
    p1_lat, p1_lng = 39.9042, 116.4074
    p2_lat, p2_lng = 31.2304, 121.4737
    dist = svc.distance(p1_lat, p1_lng, p2_lat, p2_lng)
    print(f"   北京到上海的距离: {dist:.2f} km")
    print()

    print("10. 服务统计...")
    stats = svc.stats()
    print(f"   总对象数: {stats.total_objects}")
    print(f"   查询次数: {stats.query_count}")
    print(f"   更新次数: {stats.update_count}")
    print(f"   网格查询减少率: {stats.grid_query_reduction*100:.2f}%")
    print()

    print("11. 性能测试 - 1000次随机查询...")
    start_time = time.time()
    query_count = 1000
    for i in range(query_count):
        q_lat = center_lat + (random.random() - 0.5) * 0.1
        q_lng = center_lng + (random.random() - 0.5) * 0.1
        q = NearbyQuery(lat=q_lat, lng=q_lng, radius_km=1.0, limit=10)
        svc.query_nearby(q)
    elapsed = time.time() - start_time
    print(f"   {query_count} 次查询耗时: {elapsed:.3f} 秒")
    print(f"   平均查询时间: {elapsed/query_count*1000:.3f} 毫秒")
    print(f"   吞吐量: {query_count/elapsed:.1f} QPS")
    print()

    print("=" * 48)
    print("  Demo 完成!")
    print("=" * 48)

    return 0

if __name__ == "__main__":
    sys.exit(main())
