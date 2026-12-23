---
name: keel-shared
description: 维护 Keel 的公共请求处理、校验与分页时使用，定位 server/internal/shared/ginutil/ginutil.go 并检查跨模块影响。
---

# 公共请求处理、校验与分页

## 入口和契约

打开 `server/internal/shared/ginutil/ginutil.go`。ParseID 只接受正 int64，BindJSON 仅解码；二者返回 false 时已写错响应，调用者立即返回。Actor 从 contextx.PrincipalFrom 取身份，不负责鉴权。

## 修改步骤

输入在 DTO 显式校验，复用 validate 的 Code、IDs、OptionalStatus；错误用 apperror，HTTP 由 response.Fail 输出。pagination.Parse 归一化 page/page_size，用 Offset 算偏移；改变默认值前检查选项接口与前端分页。

## 最小验证

仓库根运行 `cd server && go test ./internal/shared/... ./internal/app`。覆盖非法 ID、空值、超限页长、空数组和错误码；核对前端 parse 与业务页 PageData。

按需阅读：[openapi](../keel-openapi/SKILL.md)、[ui](../keel-ui/SKILL.md)、[middleware](../keel-middleware/SKILL.md)。
