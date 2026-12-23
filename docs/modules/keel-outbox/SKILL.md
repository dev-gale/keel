---
name: keel-outbox
description: 修改或排查 Keel 的事务事件投递与重试时使用，定位 Enqueue 及关联测试。
---

# 事务事件投递与重试

从仓库根定位 `server/internal/platform/outbox/outbox.go`，先查 `Enqueue`。只核实本次变更涉及的分支。

## 调用链与边界

Repository.Enqueue 有环境事务则加入，否则独立写入 outbox_events。Claim 按到期条件使用 FOR UPDATE SKIP LOCKED 并增加 attempts；Worker.RunOnce 再分发。

## 修改要点

在业务事务内入队并返回错误；在所属模块导出处理器，server/internal/app/outbox.go 的 newOutboxWorker 拒绝重复 kind。领取锁不覆盖整个业务处理，处理器应幂等；检查 MarkDone、MarkFailure 和重试时间。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/outbox`。覆盖 TestEnqueueRollbackDoesNotPersist、TestWorkerRetriesFailedEvent；验证旧 payload 重放不会重复产生副作用。

相关：[uow](../keel-uow/SKILL.md)、[authz](../keel-authz/SKILL.md)、[dictionary](../keel-dictionary/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
