---
title: 为什么是 Keel
description: Keel 的定位、它与 CRUD 代码生成器的区别，以及面向人类开发者与 AI Agent 的设计取舍。
---

Keel（龙骨）是一套完整的开源中后台框架：Go + PostgreSQL 的后端、Umi Max + antd 的管理端，
内置双 Token 认证、Casbin 三级授权、统一审计、应用层加密与多租户 RLS，
并原生支持 MCP / Agent Skills / llms.txt 三件套。

它同时面向两类用户：**人类开发者**和 **AI Agent**。

## 定位

多数中后台脚手架解决的是"把表变成页面"。Keel 解决的是"把一套系统长期跑下去"：

| 关注点 | 脚手架通常的答案 | Keel 的答案 |
| --- | --- | --- |
| 认证 | JWT，签发即生效，无法真正下线 | 不透明双 Token + 服务端会话 + 重放检测 |
| 授权 | 角色 → 菜单，前后端各写一份 | Casbin 角色 → 菜单 → API 三级，策略热更新 |
| 审计 | 只记操作日志，靠业务代码手写 | 统一 `sys_logs`，中间件自动记录请求与变更 |
| 链路 | 内网明文 | ECDH + HKDF + AES-256-GCM 应用层加密 |
| 多租户 | 每个查询手动加 `tenant_id` | PostgreSQL RLS + FORCE，连接级会话变量 |
| 可观测 | 只有日志 | Prometheus 直方图 + OTel 追踪 + 运维端点 |
| AI 接入 | 无 | llms.txt + Skills + MCP Server |

## 与"又一个 CRUD 模板"的区别

**1. 安全边界在服务端，而不是在前端。**

Access Token 是 256 bit 随机串，只存在 Redis；Refresh Token 存 PostgreSQL 且只存 HMAC-SHA256 哈希；
会话有绝对上限、轮换代次与重放检测。用户改密、角色变更、租户禁用都会通过 `security_version`
在下一次请求即时生效——没有"JWT 签名有效就放行"的灰色窗口。

**2. 权限变更走事务后事件，不走"重启服务"。**

写方在一个数据库事务里改授权表并写入 `outbox_events`，提交后 bump Redis 版本号并广播，
各实例通过 Pub/Sub 增量追赶、20 秒轮询兜底、超过 300 秒强制全量刷新。改一个角色的菜单，
不需要登出所有人。

**3. 审计不是可选项，是中间件。**

每个请求自动落一行 `request` 日志，每个写操作额外落一行 `operation` 日志，
登录成功失败落 `login` 日志。三类日志同表、单表判别列、按类型差异化保留期。

**4. 明确的分层与单向依赖。**

业务模块之间不互相 import，平台能力只被业务模块引用。新增一个模块的边界是"7 个文件 + 一次注册"，
不是"改 4 个目录里的 40 个文件"。

## 三件套卖点

### 不透明双 Token

- Access 15 分钟，Redis `auth:access:<hash>`，仅内存态
- Refresh 7 天，HttpOnly Cookie，`Path=/api/v1/auth`，PostgreSQL 只存哈希
- 会话绝对上限 30 天，单用户最多 10 个会话
- 每次刷新 generation + 1，旧记录标记 `used_at` 与 `replaced_by_id`
- 已用或已撤销的 Refresh 再次出现即判定重放，整个会话被撤销

细节见 [认证：为什么不用 JWT](/keel/guide/auth/)。

### Casbin 三级授权

角色授予菜单，菜单关联 API，API 携带 `method + path`，最终形成 Casbin 策略。
模型内联为 Go 字符串，`keyMatch2` 支持路径参数，支持角色继承与 `act == "*"`。
超管直通，普通用户命中进程内决策缓存。

细节见 [权限：Casbin 三级授权](/keel/guide/rbac/)。

### AI 原生接入

- `GET /llms.txt`：从 `sys_apis` 注册表与技能清单生成的 Markdown 索引，公开可读
- `GET /api/v1/skills`：仓库自带 `skills/<name>/SKILL.md` 操作技能，走正常鉴权
- `POST /mcp`：MCP 2025-06-18 协议，6 个只读工具，复用同一套 `Authorize` 判定

细节见 [AI 原生总览](/keel/guide/ai/)。

## 目标用户

**适合你，如果：**

- 要做一套会被长期维护的企业内部系统，需要审计、权限、多租户这些"必须有但不性感"的能力
- 团队使用 Go，希望业务代码集中在一个模块目录内，而不是散落在 handler / service / dao 三棵树上
- 希望把 AI Agent 当作一等公民接入：让它自己发现接口、读技能、调只读工具做巡检
- 需要可验证的安全语义：会话能被真正撤销，权限变更能被证明生效

**不适合你，如果：**

- 你只需要一个单表增删改查的演示
- 你不想运行 PostgreSQL 与 Redis（Keel 的认证与权限缓存依赖两者）
- 你希望使用 ORM 自动迁移（Keel 只走 golang-migrate 版本化 SQL）

## 技术栈

| 层 | 选型 |
| --- | --- |
| 后端语言 | Go 1.27.4 |
| HTTP | Gin 1.12 |
| ORM | GORM 1.31 + pgx 5.10 |
| 授权 | Casbin 2.135 |
| 迁移 | golang-migrate 4.20 |
| 数据库 | PostgreSQL 19 |
| 缓存 / 会话 | Redis 8 |
| 前端 | Umi Max 4.7 / antd 6.6 / React 19 / TypeScript 6 |

## 下一步

- 想在五分钟内跑起来：[快速开始](/keel/guide/getting-started/)
- 想理解目录为什么这么分：[目录与模块边界](/keel/guide/structure/)
- 想照着写第一个模块：[新增一个业务模块](/keel/guide/add-module/)
- 想看源码：[github.com/dev-gale/keel](https://github.com/dev-gale/keel)
