---
name: keel-uow
description: 修改或排查 Keel 的跨模块事务和提交后回调时使用，定位 UnitOfWork.Do 及关联测试。
---

# 跨模块事务和提交后回调

从仓库根定位 `server/internal/platform/uow/uow.go`，先查 `UnitOfWork.Do`。只核实本次变更涉及的分支。

## 调用链与边界

Do 在上下文已有事务时直接复用，不创建嵌套保存点。外层 GORM Transaction 成功后才按顺序执行 hooks。Tx 与 FromContext 读取环境事务。

## 修改要点

将回调收到的上下文传给所有仓储及下游服务，错误向外返回。AfterCommit 在无 hooks 的上下文不注册，回调失败也不能回滚已提交数据；可靠副作用使用同事务 Outbox。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/uow`。检查 TestAfterCommitRollbackDoesNotRun，补嵌套失败、成功只触发一次和下游误用外层连接的回归。

相关：[database](../keel-database/SKILL.md)、[outbox](../keel-outbox/SKILL.md)、[session](../keel-session/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
