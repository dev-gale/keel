---
name: keel-config
description: 维护 Keel 的配置加载和启动校验时使用，定位 server/internal/config/config.go 并检查跨模块影响。
---

# 配置加载和启动校验

## 入口和契约

打开 `server/internal/config/config.go`。Load 读取 YAML 后依次调用 applyEnv、applyDefaults、Validate；命令行入口在 server/cmd/api/main.go。仓库根用 `go -C server run ./cmd/api` 启动，配置路径相对 server/，迁移与运维凭据不得注入 API 进程。

## 修改步骤

增加字段时逐一核对 YAML 名、环境变量映射、零值语义及生产校验；布尔开关需区分未配置和显式关闭。同步 .env.example、configs 示例及实际使用该值的装配点，不能假设 .env 被 Go 自动加载。

## 最小验证

仓库根运行 `cd server && go test ./internal/config`。跨环境测试默认值、覆盖、错误配置和非法组合；不要输出实际 DSN 或密钥。

按需阅读：[assembly](../keel-assembly/SKILL.md)、[ops](../keel-ops/SKILL.md)。
