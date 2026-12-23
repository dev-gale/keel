---
name: keel-datascope
description: 修改或排查 Keel 的组织数据范围与行级过滤时使用，定位 Resolve 及关联测试。
---

# 组织数据范围与行级过滤

从仓库根定位 `server/internal/platform/datascope/scope.go`，先查 `Resolve`。只核实本次变更涉及的分支。

## 调用链与边界

从 gin.go 的 RequestScope 或 RequireAllDataScope 找入口。核对 sys_roles.data_scope 与 sys_role_orgs，区分 all、self、org、org_children、custom_org。

## 修改要点

按查询主体选 UserCondition、OrgCondition、ExistsUserCondition 或 CanAccessOrg。SQL 别名必须由代码固定；同一范围应用于计数、列表、详情及写入目标。空范围不能变成无 WHERE。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/datascope ./internal/app`。运行 TestResolverScopes；对比普通用户、多角色、无组织及跨组织请求，检查总数也不泄漏。

相关：[org](../keel-org/SKILL.md)、[role](../keel-role/SKILL.md)、[user](../keel-user/SKILL.md)、[authz](../keel-authz/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
