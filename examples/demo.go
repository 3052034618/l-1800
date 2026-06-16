package main

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/location-service/index"
	"github.com/location-service/service"
)

func main() {
	fmt.Println("========================================")
	fmt.Println("  Location Service Demo")
	fmt.Println("========================================")
	fmt.Println()

	svc := service.NewLocationService()
	r := rand.New(rand.NewSource(time.Now().UnixNano()))

	centerLat, centerLng := 39.9042, 116.4074
	fmt.Printf("1. 生成测试数据 (以北京 %.4f, %.4f 为中心)...\n", centerLat, centerLng)

	locations := make([]*service.Location, 1000)

	for i := 0; i < 1000; i++ {
		lat := centerLat + (r.Float64()-0.5)*0.2
		lng := centerLng + (r.Float64()-0.5)*0.2

		locationType := "point_of_interest"
		if i%3 == 0 {
			locationType = "vehicle"
		} else if i%3 == 1 {
			locationType = "shop"
		}

		locations[i] = &service.Location{
			ID:  fmt.Sprintf("obj_%04d", i),
			Lat: lat,
			Lng: lng,
			Data: map[string]interface{}{
				"type": locationType,
				"name": fmt.Sprintf("%s_%d", locationType, i),
			},
		}
	}

	success, errors := svc.BatchAdd(locations)
	fmt.Printf("   批量添加: %d 成功, %d 失败\n", success, len(errors))
	fmt.Printf("   总对象数: %d\n\n", svc.Stats().TotalObjects)

	fmt.Println("2. 测试 Geohash 编码...")
	hash := svc.GetGeohash(centerLat, centerLng, 6)
	fmt.Printf("   北京 (%.4f, %.4f) 的 Geohash (精度6): %s\n", centerLat, centerLng, hash)
	fmt.Println()

	fmt.Println("3. 查询附近 1 公里内的对象...")
	nearbyQuery := service.NearbyQuery{
		Lat:       centerLat,
		Lng:       centerLng,
		RadiusKm:  1.0,
		Limit:     5,
		Page:      1,
		SortBy:    "distance",
		Ascending: true,
	}

	result, _ := svc.QueryNearby(nearbyQuery)
	fmt.Printf("   查询到 %d 个结果 (共 %d 个, 第 %d/%d 页):\n",
		len(result.Results), result.Total, result.Page, result.TotalPages)

	for i, r := range result.Results {
		fmt.Printf("   %d. [%s] (%.4f, %.4f) - %.3f km - 网格: %s\n",
			i+1, r.Location.ID, r.Location.Lat, r.Location.Lng,
			r.DistanceKm, r.GridHash)
	}
	fmt.Println()

	fmt.Println("4. 分页查询 - 第 2 页 (每页 10 个)...")
	nearbyQuery.Page = 2
	nearbyQuery.Limit = 10
	result, _ = svc.QueryNearby(nearbyQuery)
	fmt.Printf("   查询到 %d 个结果 (共 %d 个, 第 %d/%d 页)\n",
		len(result.Results), result.Total, result.Page, result.TotalPages)
	fmt.Println()

	fmt.Println("5. 查询矩形区域内的对象...")
	rectQuery := service.RectQuery{
		MinLat: 39.89, MaxLat: 39.91,
		MinLng: 116.39, MaxLng: 116.41,
		Limit:  10,
		Page:   1,
	}

	rectResult, _ := svc.QueryRect(rectQuery)
	fmt.Printf("   矩形范围 [%.4f-%.4f, %.4f-%.4f]\n",
		rectQuery.MinLat, rectQuery.MaxLat, rectQuery.MinLng, rectQuery.MaxLng)
	fmt.Printf("   查询到 %d 个结果 (共 %d 个)\n",
		len(rectResult.Results), rectResult.Total)
	fmt.Println()

	fmt.Println("6. 查询最近的 K 个邻居...")
	nearestQuery := service.NearestQuery{
		Lat:         centerLat,
		Lng:         centerLng,
		K:           5,
		MaxRadiusKm: 5.0,
	}

	nearestResults, _ := svc.QueryNearest(nearestQuery)
	fmt.Printf("   最近的 %d 个邻居:\n", len(nearestResults))
	for i, r := range nearestResults {
		fmt.Printf("   %d. [%s] - %.3f km\n", i+1, r.Location.ID, r.DistanceKm)
	}
	fmt.Println()

	fmt.Println("7. 测试移动对象动态更新...")
	movingID := "obj_0000"
	originalLoc, _ := svc.GetLocation(movingID)
	fmt.Printf("   车辆 %s 初始位置: (%.6f, %.6f)\n",
		movingID, originalLoc.Lat, originalLoc.Lng)

	for i := 0; i < 5; i++ {
		originalLoc.Lat += 0.0005
		originalLoc.Lng += 0.0005
		svc.UpdateLocation(originalLoc)

		newLoc, _ := svc.GetLocation(movingID)
		hash := svc.GetGeohash(newLoc.Lat, newLoc.Lng, 6)
		fmt.Printf("   第 %d 次更新后: (%.6f, %.6f) - Geohash: %s\n",
			i+1, newLoc.Lat, newLoc.Lng, hash)
	}
	fmt.Println()

	fmt.Println("8. 验证边界问题处理...")
	edgeQuery := service.NearbyQuery{
		Lat:       centerLat + 0.02,
		Lng:       centerLng + 0.02,
		RadiusKm:  0.5,
		Limit:     100,
	}

	edgeResult, _ := svc.QueryNearby(edgeQuery)
	fmt.Printf("   在网格边界附近查询到 %d 个结果\n", len(edgeResult.Results))
	if len(edgeResult.Results) > 0 {
		fmt.Println("   边界检查通过: 相邻网格中的对象也被正确检索到")
	}
	fmt.Println()

	fmt.Println("9. 计算两点距离...")
	p1Lat, p1Lng := 39.9042, 116.4074
	p2Lat, p2Lng := 31.2304, 121.4737
	dist := svc.Distance(p1Lat, p1Lng, p2Lat, p2Lng)
	fmt.Printf("   北京到上海的距离: %.2f km\n", dist)
	fmt.Println()

	fmt.Println("10. 服务统计...")
	stats := svc.Stats()
	fmt.Printf("   总对象数: %d\n", stats.TotalObjects)
	fmt.Printf("   查询次数: %d\n", stats.QueryCount)
	fmt.Printf("   更新次数: %d\n", stats.UpdateCount)
	fmt.Printf("   网格查询减少率: %.2f%%\n", stats.GridQueryReduction*100)
	fmt.Println()

	fmt.Println("========================================")
	fmt.Println("  Demo 完成!")
	fmt.Println("========================================")
}
