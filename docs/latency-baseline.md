# 接口延迟 A/B 实测（Day0 打点 + 代码级优化）

> 实施依据：`docs/latency-optimization-plan.md`（方案）与本轮 Day0 打点四项 + 8 项代码级采纳项。
> 环境：基准专用库 keel_bench（2 租户种子）、vegeta、全路由经应用层加密（payload v1）、零错误。

## 构建对照

- **before**：`69029cb`（日志三合一后，延迟优化前）
- **after**：`68d28f3`（Day0 打点四项 + 9 项 perf 提交，见 `perf/api-latency` 分支提交清单）

## GET overall（rate=100/s × 60s × 2 轮，取两轮最差，ms）

| 指标 | before | after | 变化 |
|---|---:|---:|---|
| P50 | 2.98 | 2.19 | **-27%** |
| P95 | 9.90 | 9.77 | ~持平 |
| P99 | 10.66 | 10.65 | 持平（已 <20ms） |
| max | 49.64 | 17.66 | **-64%** |

分路由 P99（两轮最差）：users 4.09、roles 6.39、dict-types 2.04、logs?type=operation 11.17 —— 全部 <20ms 达标。

## login（rate=5/s × 60s × 2 轮，ms；目标 ≤300ms）

| 指标 | before 稳态(r2) | after 稳态(r2) |
|---|---:|---:|
| P50 | 66.0 | 65.9 |
| P95 | 68.5 | 68.2 |
| P99 | 70.1 | 69.4 |

由 Argon2id 哈希主导（方案判定为安全下限，不在优化范围）。r1 冷启动离群为首次哈希+建连。

## 打点开销

外层 HTTP 计时 + 状态传递 + 直方图观测基准：950~1968 ns/op、400 B/op、3 allocs/op ≈ 0.002ms，远低于 0.5ms 预算（`BenchmarkHandlerInstrumentation`）。

## 结论

常规路由在基准规模下 before 即已达标；本轮打点提供生产 20ms 达标率监控能力（`http_server_handler_duration_seconds_bucket{le="0.02"}`），代码级项改善 P50 约 27%、尾部收敛 64%，并在更大规模（角色成员聚合、count 投影、菜单 O(n) 组树）提供额外余量。架构级项按方案暂缓。

原始数据与复现：/tmp/pa-bench/（config、种子、raw 输出、before.md/after.md、metrics-before.txt）。
