---
name: keel-openapi
description: 维护 Keel 的OpenAPI 分片与接口契约时使用，定位 server/api/openapi.yaml 并检查跨模块影响。
---

# OpenAPI 分片与接口契约

## 入口和契约

打开 `server/api/openapi.yaml`。入口 paths 指向 server/api/modules/*.yaml，公共结构看 common.yaml；TestOpenAPI 遍历入口和模块，检查 YAML 与引用。

## 修改步骤

按既有路径的 $ref 结构挂接，在所属分片维护方法、参数、请求体、响应及权限。将 Gin :id 映射为 {id}。反查真实 handler 和 DTO，不根据 TypeScript 接口猜字段是否可选。

## 最小验证

仓库根运行 `cd server && go test ./api ./internal/app`。检查 references_test.go、路由基线和普通角色授权。不能把文档解析通过等同于请求可用。

按需阅读：[api](../keel-api/SKILL.md)、[assembly](../keel-assembly/SKILL.md)、[shared](../keel-shared/SKILL.md)。
