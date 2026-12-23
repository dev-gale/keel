---
name: keel-redis
description: 修改或排查 Keel 的Redis 客户端与缓存依赖时使用，定位 Open 及关联测试。
---

# Redis 客户端与缓存依赖

从仓库根定位 `server/internal/platform/redis/redis.go`，先查 `Open`。只核实本次变更涉及的分支。

## 调用链与边界

Open 使用配置的地址、口令和 DB，连接及读写超时为三秒，Ping 失败关闭客户端。指标钩子在 metrics.go。会话、字典、策略通知和任务锁有不同一致性要求。

## 修改要点

先定位业务键所有者，逐项核对命名空间、过期、主动失效、失败语义和重试。会话不可用与普通缓存未命中不能等同。不要在共享库清库或用真实会话调试。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/auth/session ./internal/app`。在专用 TEST_REDIS_ADDR 上校验冷/热缓存、失效和故障恢复；检查 ready 对依赖失败的反馈。

相关：[dictionary](../keel-dictionary/SKILL.md)、[session](../keel-session/SKILL.md)、[authz](../keel-authz/SKILL.md)、[job](../keel-job/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
