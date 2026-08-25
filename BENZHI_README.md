基于 Go 实现的 FiberTower 项目，一款光纤拉丝塔联控服务，协调预制棒、拉丝炉、张力、固化和收线状态。

服务以本地事件日志和原子快照保存运行状态，通过 JSON API 提供健康探测、操作、设备、联锁和事件查询。

运行：

```text
go run ./cmd/fibertower -addr 127.0.0.1:21232 -data ./data
```

离线构建：

```text
go build -mod=vendor ./...
```
