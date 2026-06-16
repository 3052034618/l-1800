# 基于 Geohash 的位置服务技术架构

## 一、项目结构

```
location-service/
├── geohash/
│   ├── geohash.go          # Geohash 核心算法
│   └── geohash_test.go     # 单元测试
├── index/
│   ├── spatial_index.go    # 空间索引实现
│   └── spatial_index_test.go # 空间索引测试
├── service/
│   └── location_service.go # 业务服务层
├── api/
│   └── handler.go          # HTTP API 处理器
├── examples/
│   └── demo.go             # 使用示例
├── main.go                 # 服务入口
├── go.mod
└── DESIGN.md               # 本文档
```

## 二、Geohash 空间索引原理

### 2.1 二维到一维的映射

Geohash 使用**Z-order 曲线**（也叫 Morton 码）将二维经纬度坐标映射到一维字符串：

```
编码过程：
1. 将经度范围 [-180, 180] 不断二分，根据点在哪一半输出 0 或 1
2. 将纬度范围 [-90, 90] 不断二分，根据点在哪一半输出 0 或 1
3. 交替组合经纬度的二进制位：经度位、纬度位、经度位、纬度位...
4. 每 5 位二进制转换为一个 Base32 字符 (0-9, b-z, 去除 a, i, l, o)

示例：北京 (39.9042, 116.4074)
Geohash(精度6) = "wx4g0b"
```

**关键代码位置**：
- 编码：[Encode](file:///d:/trae-bz/TraeProjects/1800/geohash/geohash.go#L37-L82)
- 解码：[Decode](file:///d:/trae-bz/TraeProjects/1800/geohash/geohash.go#L84-L128)

### 2.2 精度与网格大小对应关系

| 精度 | 网格大小(约) | 适用场景 |
|------|-------------|----------|
| 1    | 2500 km     | 全球级   |
| 2    | 630 km      | 大洲级   |
| 3    | 78 km       | 国家级   |
| 4    | 19.5 km     | 省级     |
| 5    | 2.4 km      | 城市级   |
| 6    | 0.61 km     | 区级     |
| 7    | 76 m        | 街道级   |
| 8    | 19 m        | 街区级   |
| 9    | 2.4 m       | 建筑级   |
| 10   | 0.6 m       | 房间级   |
| 11   | 7.4 cm      | 精确级   |
| 12   | 1.9 cm      | 亚米级   |

**代码位置**：[DefaultPrecisions](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L25-L38)

## 三、核心功能实现

### 3.1 多层索引结构

系统为每个对象维护 12 层精度的索引：

```
对象 (lat, lng)
    ├─→ Geohash(精度1) → 存入 grids[1]
    ├─→ Geohash(精度2) → 存入 grids[2]
    ...
    └─→ Geohash(精度12) → 存入 grids[12]
```

**数据结构**：
```go
type SpatialIndex struct {
    grids       map[int]GridMap      // 12层精度的网格
    objectStore map[string]*LocationObject // 对象主存储
}

type GridMap map[string]map[string]*LocationObject
// grid[precision][geohash] = {对象ID: 对象指针}
```

**代码位置**：[SpatialIndex](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L42-L48)

### 3.2 附近查询（N公里内）

查询流程：

1. **选择精度**：根据查询半径选择合适的 Geohash 精度
   - 半径1公里 → 精度5或6
   - 半径5公里 → 精度4或5
   - 代码：[PrecisionForRadius](file:///d:/trae-bz/TraeProjects/1800/geohash/geohash.go#L183-L208)

2. **获取相关网格**：获取中心点的 Geohash 及其 8 个相邻网格
   - 代码：[GetNeighborsIncludingSelf](file:///d:/trae-bz/TraeProjects/1800/geohash/geohash.go#L172-L181)

3. **网格扩展**：BFS 扩展，检查与查询范围相交的所有网格
   - 代码：[expandSearchHashes](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L411-L452)

4. **收集候选**：只从相关网格中收集对象候选
   - 代码：[collectCandidates](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L458-L479)

5. **精确过滤**：使用 Haversine 公式计算真实距离，过滤超出范围的对象
   - 代码：[filterAndSortCandidates](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L481-L519)

6. **排序分页**：按距离排序后分页返回
   - 代码：[QueryNearby](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L228-L297)

### 3.3 矩形区域查询

查询流程：

1. 计算矩形中心点和对角线距离
2. 选择合适精度，获取初始相关网格
3. BFS 扩展所有与矩形相交的网格
4. 收集候选对象，检查是否在矩形内
5. 排序分页返回

**代码位置**：[QueryRect](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L299-L375)

### 3.4 K近邻查询

查询流程：

1. 从小半径开始查询最近的 K 个对象
2. 如果结果不足 K 个，扩大半径重试
3. 返回最近的 K 个结果

**代码位置**：[QueryNearestNeighbor](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L377-L409)

## 四、关键技术问题解决方案

### 4.1 边界问题处理

**问题**：查询点靠近网格边缘时，最近的对象可能在相邻网格中。

```
┌──────────┬──────────┐
│          │ ● (最近)│
│  网格A   │  网格B  │
│  ● (查询)│          │
└──────────┴──────────┘
```

**解决方案**：

1. **相邻网格检查**：查询时不仅检查当前网格，还检查 8 个相邻网格
   - 代码：[GetNeighbors](file:///d:/trae-bz/TraeProjects/1800/geohash/geohash.go#L130-L170)

2. **BFS 网格扩展**：从初始 9 个网格开始，向外扩展所有与查询范围相交的网格
   - 代码：[expandSearchHashes](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L411-L452)

3. **两级过滤**：
   - 粗过滤：Geohash 网格索引（O(log N) 找到相关网格）
   - 精过滤：Haversine 距离计算（O(K)，K是候选数量，远小于N）

**测试验证**：[TestSpatialIndex_BoundaryEdge](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index_test.go#L267-L315)

### 4.2 动态更新（移动对象）

**问题**：车辆等移动对象位置频繁变化，需要高效维护索引。

**解决方案**：

1. **增量更新**：对象位置改变时，只更新相关索引条目
   - 代码：[updateLocked](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L130-L141)

2. **智能重索引**：
   - 检查位置是否真正改变
   - 计算新旧 Geohash
   - 从旧网格删除，添加到新网格
   - 代码：[removeFromGridsLocked](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L160-L172)

3. **多层级同时更新**：12 层精度索引同时更新，保证各种查询半径都能命中

**测试验证**：[TestSpatialIndex_MovingObject](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index_test.go#L317-L352)

### 4.3 分页机制

**问题**：查询半径内对象很多（如城市中心查询1公里可能有上万个对象），需要分页。

**解决方案**：

1. **服务端分页**：
   - 支持 `limit` 和 `offset` 参数
   - 返回总数量、总页数、当前页信息
   - 代码：[QueryResponse](file:///d:/trae-bz/TraeProjects/1800/service/location_service.go#L51-L57)

2. **排序保证**：先按距离排序，再分页
   - 代码：[filterAndSortCandidates](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L509-L516)

3. **游标分页优化**（可扩展）：
   - 对于超大数据集，可改用基于游标分页
   - 避免 offset 过大时的性能问题

**测试验证**：[TestSpatialIndex_Pagination](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index_test.go#L229-L265)

## 五、性能分析

### 5.1 时间复杂度

| 操作 | 时间复杂度 | 说明 |
|------|-----------|------|
| 添加 | O(P) | P为精度层数(12)，常数时间 |
| 更新 | O(P) | 删除旧索引 + 添加新索引 |
| 删除 | O(P) | 从各层索引删除 |
| 附近查询 | O(G + K log K) | G为相关网格数，K为候选数 |
| 矩形查询 | O(G + K log K) | 同上 |
| K近邻 | O(G + K log K) | 可能需要多次半径扩展 |

### 5.2 空间复杂度

- 主存储：O(N)，N为对象数
- 索引存储：O(P * N) = O(12N) ≈ O(N)
- 实际中，不同精度的网格共享对象指针，空间开销可接受

### 5.3 查询性能优势

传统全表扫描 vs Geohash 索引：

```
全表扫描:
  查询时间 = O(N) * 距离计算时间
  N=100万 → 100万次距离计算

Geohash索引:
  查询时间 = O(log N) 找网格 + O(K) * 距离计算
  K ≈ N * (查询区域面积 / 总覆盖面积)
  N=100万, 查询半径1公里 → K≈几百, 性能提升上千倍
```

**测试验证**：[TestSpatialIndex_LargeDataset](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index_test.go#L354-L401)

## 六、API 接口

### 6.1 位置管理

```
POST   /api/locations           - 添加位置
GET    /api/locations           - 列出所有位置
GET    /api/locations/{id}      - 获取单个位置
PUT    /api/locations/{id}      - 更新位置
DELETE /api/locations/{id}      - 删除位置
```

### 6.2 批量操作

```
POST   /api/locations/batch     - 批量添加
PUT    /api/locations/batch     - 批量更新
DELETE /api/locations/batch     - 批量删除
```

### 6.3 查询接口

```
GET/POST /api/query/nearby      - 半径查询
  参数: lat, lng, radius_km, limit, page, sort_by

GET/POST /api/query/rect        - 矩形查询
  参数: min_lat, max_lat, min_lng, max_lng, limit, page

GET/POST /api/query/nearest     - K近邻查询
  参数: lat, lng, k, max_radius_km
```

### 6.4 工具接口

```
GET    /api/stats               - 服务统计
GET    /api/geohash?lat=&lng=   - 获取Geohash
GET    /api/geohash/{hash}      - 解码Geohash
GET    /api/distance            - 计算两点距离
```

**代码位置**：[RegisterRoutes](file:///d:/trae-bz/TraeProjects/1800/api/handler.go#L353-L377)

## 七、并发安全

使用 `sync.RWMutex` 保证并发安全：
- 读取操作（查询）使用读锁，支持并发读取
- 写入操作（增删改）使用写锁，保证原子性

**代码位置**：[SpatialIndex.mu](file:///d:/trae-bz/TraeProjects/1800/index/spatial_index.go#L43)

## 八、与其他空间索引的比较

| 特性 | Geohash | R树 | 四叉树 |
|------|---------|-----|--------|
| 实现复杂度 | 简单 | 复杂 | 中等 |
| 二维到一维映射 | Z-order曲线 | 最小外接矩形 | 空间递归划分 |
| 范围查询 | 需要检查相邻网格 | 高效 | 高效 |
| 最近邻查询 | 需要半径扩展 | 高效 | 中等 |
| 动态更新 | 简单（删除+重插） | 复杂（可能需要重新平衡） | 中等 |
| 数据库支持 | 广泛（Redis, MongoDB, PostgreSQL） | 部分支持 | 较少 |
| 分页支持 | 好（先排序再分页） | 中等 | 中等 |
| 缓存友好 | 好（字符串键可缓存） | 差 | 中等 |

**本方案选择 Geohash 的原因**：
1. 实现简单，易于理解和维护
2. 字符串编码便于传输和调试
3. 广泛的数据库支持，便于后续持久化
4. 动态更新简单，适合移动对象场景
5. 相邻网格检查有效解决边界问题

## 九、扩展方向

1. **持久化**：集成 Redis Geohash 或 PostgreSQL PostGIS
2. **分布式**：支持水平扩展，按 Geohash 前缀分片
3. **地理围栏**：支持多边形区域查询
4. **轨迹存储**：存储移动对象的历史轨迹
5. **实时推送**：对象进入/离开区域时触发通知
6. **性能监控**：添加 Prometheus 监控指标

## 十、运行方式

```bash
# 运行测试
go test ./geohash/... -v
go test ./index/... -v

# 运行演示
go run examples/demo.go

# 启动服务
go run main.go
```
