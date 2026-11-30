# 前后端缺陷修复计划

- 输入来源
  - 前端：`tmp/agents/claude-frontend-review.md`（F-01 ~ F-82）
  - 后端：`tmp/agents/codex-backend-review.md`（P1-01 ~ P1-10、P2-01 ~ P2-05，下文写作「BE-P1-xx / BE-P2-xx」，避免和级别名混淆）
- 路径约定：前端路径相对 `frontend/`，与前端报告一致；后端路径以 `server/` 开头，与后端报告一致。行号沿用两份报告，指审查时的工作区版本，动手修改前请先核对。
- 工作量：**S** ≤ 0.5 人日；**M** 1~2 人日；**L** 3~5 人日。
- 归属：**FE** 前端 / **BE** 后端 / **FE+BE** 交叉项，需要前后端联合交付。

### 设计约束（所有修复都必须遵守）

| # | 约束 | 对本计划的影响 |
|---|---|---|
| C1 | 不透明双 Token：Access Token 只存内存，Refresh Token 放 HttpOnly Cookie；会话存 Redis；Refresh 轮换 + 撤销 | 不引入 JWT，也不引入任何自包含签名令牌。下载鉴权、会话版本校验都基于 Redis 中的不透明随机值 |
| C2 | Casbin 内存策略 | 策略仍在每个实例内存中加载，只改进「何时 reload、怎么通知、失败怎么处理」 |
| C3 | DTO 手写 `Validate()`，不用 struct tag 反射验证 | 新增的查询参数和请求体（status/start_at/end_at/ticket 等）都在 DTO 的 `Validate()` 里手写校验 |
| C4 | 迁移用版本化 SQL，禁止 AutoMigrate | 新增字段和表（security_version、outbox、审计 result 等）都写成版本化 up/down SQL |
| C5 | 单租户模式：UI 隐藏租户，后端保留租户能力和 RLS | 前端不展示租户入口；后端的租户撤销、租户版本号、RLS 全部保留并正确实现 |

---

## 1. 摘要

### 1.1 缺陷总量与分布

| 来源 | P0 | P1 | P2 | 合计 |
|---|---:|---:|---:|---:|
| 前端（F-xx） | 4 | 31 | 47 | 82 |
| 后端（BE-xx） | 0 | 10 | 5 | 15 |
| **合计** | **4** | **41** | **52** | **97** |

各阶段处理范围：阶段一 4 条 P0 + 21 条安全一致性 P1（后端 10、前端 11）；阶段二 20 条前端 P1；阶段三 52 条 P2，按主题归入 backlog（其中 F-77、F-79、F-80、BE-P2-01 因交叉依赖提前到阶段一或阶段二，见第 4 节）。

### 1.2 三条最重要的结论

1. **会话撤销和凭据发布不可靠，是本次风险最高的问题。** 后端 10 条 P1 里有 8 条（BE-P1-01/02/03/05/06/07/08/10）出自同一个根因：数据库事务和 Redis 副作用之间没有协调，撤销靠逐条删除 Redis key，而且失败只打日志。修法统一为三件事：**用户/租户安全版本号 + 事务提交后 outbox + Redis 多步写用 Lua 原子化**。这套方案在不透明 Token 体系内完成，不需要也不允许改成 JWT。
2. **前端 4 条 P0 里，两条（F-02 下载、F-03 MFA 首登绑定）会让功能直接不可用，而且都要后端配合**，必须作为交叉项由前后端一起交付；另外两条（F-01 删除确认、F-04 目录过滤）是低成本快修，当天就能上线。
3. **前端大部分 P1 是公共层的系统性问题**：查询项和 request 参数没对齐（F-11~F-15）、错误被吞（F-09/F-10/F-21）、权限判定有两套实现（F-07 与 F-77）。应该在 `TablePage`、`apiRequest`、`buildPageQuery`、`access.ts` 这几个公共层一次修好，不要逐页打补丁。同时要注意几处隐性耦合：**F-07 必须和 F-77 一起修**，否则管理员（权限 `*`）会被拦成 403；**BE-P2-01 不能改成 HTTP 204**，否则会同时打破 `request.ts:90` 的解析和 `tests/e2e/api-flow.cjs:71`。

---

## 2. 修复优先级矩阵

排序规则：P0 全部最先修；P1 按「安全一致性 > 可用性 > 体验」排序；P2 全部进 backlog（被交叉项依赖的个别 P2 随主题提前）。

| 优先级 | 类别 | 条目 | 阶段 |
|---|---|---|---|
| **0** | P0 | F-01、F-02、F-03、F-04 | 阶段一 |
| **1** | P1 · 安全一致性（后端） | BE-P1-10（基础设施）→ BE-P1-01、BE-P1-08、BE-P1-02、BE-P1-03、BE-P1-06、BE-P1-07、BE-P1-05 → BE-P1-04 → BE-P1-09 | 阶段一 |
| **1** | P1 · 安全一致性（前端） | F-05、F-06、F-07（连带 F-77）、F-21、F-25、F-26、F-27、F-17、F-18、F-16、F-24 | 阶段一 |
| **2** | P1 · 可用性 | F-09、F-10、F-08（连带 F-79/F-80）、F-11、F-12、F-13、F-14、F-15、F-20、F-23、F-22、F-28、F-29、F-30、F-33、F-34、F-31 | 阶段二 |
| **3** | P1 · 体验 | F-32、F-35、F-19 | 阶段二 |
| **4** | P2 backlog | F-36 ~ F-82（不含已提前的 F-77/F-79/F-80）、BE-P2-01 ~ BE-P2-05 | 阶段三 |

分类说明：
- F-16（回车重复提交）归入安全一致性，因为它会让 MFA 动态码被判为重放，属于 MFA 流程的一部分，和交叉项 X-4 一起修。
- F-24（组织无法移到根）归入安全一致性，因为它会导致数据状态和用户意图不一致（静默不生效）。
- F-18（改密规则弱于后台）归入安全一致性：密码策略在前后端两处不一致，而且没有确认密码字段，输错一次就可能把账号锁死。

---

## 3. 分阶段计划

### 阶段一：P0 + 安全类 P1

建议按下面的子批次顺序交付。1-A 是前端快修，可以和后端的 1-B 并行。

| 子批次 | 内容 | 依赖 |
|---|---|---|
| 1-A | 前端快修：F-01、F-04、F-25、F-17、F-16、F-24、F-18、F-21 | 无 |
| 1-B | 后端基础设施：BE-P1-10（应用层事务协调器 + outbox + security_version 迁移） | 无 |
| 1-C | 交叉主题 X-1 会话撤销可靠性：BE-P1-01/02/03/05/06/07/08 | 1-B |
| 1-D | 交叉主题 X-5 权限一致性：BE-P1-04、F-05、F-06、F-07(+F-77) | 1-B |
| 1-E | 交叉主题 X-2 下载鉴权：F-02 | 无 |
| 1-F | 交叉主题 X-4 MFA 绑定：F-03、F-27、F-26 | 1-C（BE-P1-06） |
| 1-G | 运维端点收紧：BE-P1-09 | 无 |

---

#### 1-A 前端快修

##### F-01 删除用户无二次确认（P0）
- **位置**：`src/pages/system/user/index.tsx:413`、`:424-426`、`:322-330`
- **方案**：Dropdown 的 `onClick` 中，`key === 'delete'` 时改为 `modal.confirm({ title: '删除用户「{username}」？', content: '删除后不可恢复', okText: '删除', okButtonProps: { danger: true }, onOk: () => removeUser(record.id) })`（用 `App.useApp()` 取 `modal`，保证主题上下文生效）。
- **验收**：点「更多 → 删除」先弹出确认框；点「取消」时 Network 面板没有 `DELETE /users/:id`；点「删除」后请求发出、列表刷新。`npm run typecheck && npm run lint` 通过。
- **工作量**：S　**归属**：FE

##### F-04 无 path 的目录连同子菜单从导航中消失（P0）
- **位置**：`src/services/menu.tsx:16`；`src/pages/system/menu/index.tsx:264`
- **方案**：两步都做。
  1. `menu.tsx` 先递归处理 children，再过滤：`button` 一律丢弃；`directory` 没有 path 时生成虚拟 key `/__dir_${menu.id}`，并且只在有可见子节点时保留；`menu` 没有 path 时丢弃。
  2. 菜单表单不强制目录填写路径（保持现有数据兼容），但在表单上提示「目录可不填路径」。
  - 注意：修好之后，原本因为没有 path 而被「意外隐藏」的租户类目录可能会重新出现（见第 5 节风险 R-2），要同时按单租户模式显式过滤租户菜单（按 `perm_code` 前缀 `tenant:` 或种子数据标识过滤，后端租户能力保持不动）。
- **验收**：新建一个不填路径的目录「测试目录」，在其下挂一个菜单，刷新后顶栏能看到「测试目录 → 子菜单」；`npm run e2e` 中「菜单无租户相关入口」仍然 PASS。
- **工作量**：S　**归属**：FE

##### F-25 撤销会话 / 重置 MFA 无确认（P1）
- **位置**：`src/pages/system/user/index.tsx:410-422`
- **方案**：复用 F-01 的 `modal.confirm`。文案写明后果：撤销会话为「该用户所有设备将被强制下线」，重置 MFA 为「该用户下次登录需重新绑定验证器」。确认按钮用危险色。
- **验收**：两个操作点击后都先弹出确认框，取消时不发请求。
- **工作量**：S　**归属**：FE

##### F-17 退出登录在网络失败时卡死（P1）
- **位置**：`src/components/AvatarDropdown/index.tsx:16-21`、`:40`；`src/services/request.ts:213-219`
- **方案**：`handleLogout` 改成 `try { await logoutRequest() } catch { /* 忽略，服务端会话由 Refresh 过期或撤销兜底 */ } finally { setInitialState(s => ({ ...s, currentUser: undefined })); history.replace(loginPath) }`。本地状态必须清理，跳转必须执行。
- **验收**：DevTools 设为 Offline 后点「退出登录」，页面跳到 `/user/login`，控制台没有未处理的 rejection。
- **工作量**：S　**归属**：FE

##### F-16 PromptModal 回车可重复提交（P1）
- **位置**：`src/components/PromptModal.tsx:44-60`、`:84`
- **方案**：`handleOk` 开头加 `if (submitting) return;`，`Input` 加 `disabled={submitting}`；顺带给 `onSubmit` 加 try/catch（属于 F-62 的一部分，成本极低，一并处理）。
- **验收**：在「提交动态码」弹窗里连按 3 次回车，Network 只出现 1 次请求。
- **工作量**：S　**归属**：FE

##### F-24 编辑组织无法移到根（P1）
- **位置**：`src/pages/system/org/index.tsx:203-208`
- **方案**：`body: { ...values, parent_id: values.parent_id ?? null }`。后端组织更新 DTO 的 `Validate()` 需要区分「字段缺失」和「显式 null」（用指针加 present 标记手写判断）；如果当前已经区分，就只改前端。
- **验收**：编辑一个子组织，清空「上级组织」后保存，刷新后它出现在根层级。请求体中有 `"parent_id": null`。
- **工作量**：S　**归属**：FE（后端只需核对）

##### F-18 修改密码规则与后台不一致（P1）
- **位置**：`src/components/AvatarDropdown/index.tsx:77-81`、`:49-53`；`src/pages/system/user/index.tsx:51-58`
- **方案**：把 `PASSWORD_RULES` 抽到 `src/constants/password.ts`，用户管理和修改密码两处共用；新增 `confirm_password` 字段，配 `dependencies: ['new_password']` 校验两次一致；弹窗套用统一布局（为 F-35 的 `<EntityModalForm>` 预留）。规则必须和后端密码策略的 `Validate()` 保持一致，以后端为准。
- **验收**：输入 `aaaaaaaaaaaa` 时前端直接提示不满足复杂度；两次密码不一致时不能提交；符合规则的密码修改成功。
- **工作量**：S　**归属**：FE

##### F-21 菜单授权抽屉吞掉加载失败（P1）
- **位置**：`src/pages/system/role/index.tsx:272-273`、`:376`
- **方案**：角色详情加载失败时，抽屉显示 `Result status="error"`，并**禁用「保存」**，防止把角色授权整体清空；API 清单加载失败时显示 `Alert type="warning" message="API 清单加载失败"`，空态文案区分「未勾选」和「加载失败」。
- **验收**：把 `GET /roles/:id` mock 成 500，抽屉里显示错误，「保存」按钮为禁用；mock `/apis` 失败时显示 warning，而不是「未勾选任何菜单」。
- **工作量**：S　**归属**：FE

---

#### 1-B 后端基础设施

##### BE-P1-10 跨模块事务边界没有真正贯通（P1）
- **位置**：`server/internal/app/app.go:206-227`；`server/internal/modules/system/user/gorm_repository.go:26-44`
- **方案**（作为 X-1 / X-5 的地基，范围只覆盖本次用到的副作用，不做通用事件总线）：
  1. 新增应用层协调器 `server/internal/platform/uow`：`Do(ctx, fn func(ctx) error) error` 统一开启事务，并把 tx 放进一个公共的 context key（替代各模块私有的 `txKey`，各模块的 `WithinTx` 改为委托给它）；提供 `AfterCommit(ctx, hook)`，hook 只在提交成功后执行。
  2. 新增 outbox：版本化 SQL 迁移建表 `outbox_events(id, tenant_id, kind, payload jsonb, attempts, next_run_at, done_at, last_error, created_at)`，带 RLS 策略，与现有租户表一致。写入和业务操作在同一个事务里完成；进程内 worker 轮询投递，指数退避；`attempts` 超过阈值时打出指标 `outbox_failed_total`。
  3. 首批事件类型：`session.purge_redis`、`authz.reload`、`dict.invalidate`（后者给阶段三的 BE-P2-03 复用）。
  4. 迁移同时新增 `users.security_version bigint not null default 0`、`tenants.security_version bigint not null default 0`（供 X-1 使用）。
- **验收**：`cd server && go test ./internal/platform/uow/... ./internal/platform/outbox/...` 通过，至少覆盖两种情况：事务回滚时 AfterCommit hook 不执行、outbox 记录不落库；worker 投递失败会重试，成功后写入 `done_at`。迁移 up/down 在空库和现有库上都能执行。
- **工作量**：L　**归属**：BE

---

#### 1-C 交叉主题 X-1：会话撤销可靠性

统一设计见第 4 节 X-1。下面每一条都落在这套设计上，不单独打补丁。

##### BE-P1-01 会话创建不是原子操作（P1）
- **位置**：`server/internal/platform/auth/session/service.go:99-126`
- **方案**：在 `uow.Do` 中依次执行 `EnforceSessionLimit`、插入 `auth_sessions`（写入当前 `user_sv/tenant_sv`）、插入首个 `auth_refresh_tokens`。提交后用 **Lua 脚本**一次性完成 `SET access:{token}` 和 `SADD session_tokens:{sid}`，两者带相同 TTL。Lua 执行失败时补偿：在数据库里把该 session 标记为 `revoked_at=now()`，同时返回错误，客户端看到的是登录失败，而不是半成品凭据。
- **验收**：用故障注入（Redis 客户端 mock 或测试 Redis 临时断开）覆盖三个失败点：refresh 插入失败、Profile 构建失败、Lua 失败。每种情况下都不能留下「DB 有效会话 + Redis 无 token」或「Redis 有 token + 集合中无登记」的组合。`go test ./internal/platform/auth/session/... -run Create` 通过。
- **工作量**：M　**归属**：BE

##### BE-P1-08 刷新轮换的 Redis 副作用不受事务保护（P1）
- **位置**：`server/internal/platform/auth/session/service.go:150-216`、`:382-403`
- **方案**：事务回调里只做数据库轮换（锁行、标记 `UsedAt`/`ReplacedByID`、插入新 refresh token），新 access token 的值只在内存中生成；`createAccessToken` 移到 `AfterCommit`，改用与 BE-P1-01 相同的 Lua 原子写。Lua 失败时补偿撤销该会话，并返回 401，前端随即走重新登录。另外新增定时校准：扫描 `session_tokens:{sid}` 集合，清理指向已撤销会话的 key。
- **验收**：模拟「数据库事务回滚」时 Redis 中没有新 access token；模拟「SADD 失败」时 SET 也不生效（Lua 保证二者同时生效或同时不生效）。现有 replay 检测测试保持通过。
- **工作量**：M　**归属**：BE

##### BE-P1-02 改密与会话撤销跨两个独立状态（P1）
- **位置**：`server/internal/platform/auth/service.go:188-208`
- **方案**：在同一个 `uow.Do` 里完成：更新密码哈希，`users.security_version += 1`，批量 `UPDATE auth_sessions SET revoked_at=now() WHERE user_id=? AND revoked_at IS NULL`（同时撤销 refresh tokens，但**保留当前会话**的话需要明确产品语义，默认全部撤销后让前端重新登录），写入 outbox `session.purge_redis`。提交后立即刷新 Redis 中的 `sv:user:{id}`（失败交给 outbox 重试）。即使 Redis 清理延迟，旧 access token 也会因为版本不一致在 `Authenticate` 中被拒绝。
- **验收**：改密后，用旧 access token 调 `GET /auth/me` 返回 401，用旧 refresh cookie 调刷新接口返回 401；在 Redis 不可用的情况下执行改密，接口要么整体失败（数据库回滚，密码没变），要么成功且旧 token 在版本缓存 TTL（≤ 60s）内失效，不能出现「密码已变但返回 500」。
- **工作量**：M　**归属**：BE

##### BE-P1-03 批量撤销有竞态，清理失败只告警（P1）
- **位置**：`server/internal/platform/auth/session/service.go:285-301`、`:304-316`
- **方案**：
  - `RevokeUserSessions(userID)`：在事务中先 `SELECT ... FROM users WHERE id=? FOR UPDATE`，然后执行版本号 +1 和一条条件 `UPDATE ... WHERE revoked_at IS NULL`。会话创建（BE-P1-01）在同一事务里读取 `security_version`，并发登录要么排在撤销之后（拿到新版本），要么在撤销之前完成（随后被批量 UPDATE 覆盖），不会漏掉。
  - `RevokeTenantSessions(tenantID)`：改为 `tenants.security_version += 1` 加一条批量 UPDATE，**不再逐条调用 `Logout`**。
  - Redis 清理走 outbox；返回值改为 `RevokeResult{Revoked int, PendingPurge bool}`，部分失败通过指标 `session_revoke_pending` 暴露，不再静默。
- **验收**：并发测试中，一个 goroutine 循环登录、另一个执行撤销，撤销返回后所有在撤销开始前签发的 token 都校验失败（`go test -race ./internal/platform/auth/session/... -run Revoke`）。
- **工作量**：M　**归属**：BE

##### BE-P1-06 MFA 启用时忽略撤销错误（P1）
- **位置**：`server/internal/platform/auth/mfa/service.go:304-316`
- **方案**：删掉 `_ =`。`confirmFactor` 和 `users.security_version += 1`、批量撤销放进同一个 `uow.Do`；Redis 清理走 outbox。事务失败时，MFA 启用整体失败并返回明确错误码 `mfa_confirm_failed`。
- **验收**：启用 MFA 后，其他设备上的旧 access token 调用接口返回 401；代码中搜索 `_ = s.revoker` 没有结果。
- **工作量**：S　**归属**：BE

##### BE-P1-07 租户禁用后可能残留可用会话（P1）
- **位置**：`server/internal/modules/system/tenant/service.go:90-108`
- **方案**：`UpdateTenant(status=disabled)` 和 `tenants.security_version += 1`、批量撤销放在同一事务。`Authenticate` 的版本校验同时比较 `tenant_sv`，从而在 access token 路径上也能拦住禁用租户（当前只有刷新路径检查租户状态）。单租户模式下 UI 不暴露该操作，但后端能力和 RLS 保留，并用测试覆盖。
- **验收**：通过 API（`/tenants/:id`，单租户模式下前端不可见）禁用租户后，该租户用户已有的 access token 立即返回 401（在版本缓存 TTL 内）。
- **工作量**：M　**归属**：BE

##### BE-P1-05 权限/角色变更后的会话撤销是 best-effort（P1）
- **位置**：`server/internal/modules/system/role/service.go:142-167`、`:205-211`；`server/internal/modules/system/user/service.go:364-375`
- **方案**：角色授权变更的事务内执行 `UPDATE users SET security_version = security_version + 1 WHERE id IN (SELECT user_id FROM user_roles WHERE role_id = ?)`（受 RLS 约束），`UserIDs` 查询错误必须让事务失败，不能再忽略；Redis 清理与 `authz.reload` 一起写进 outbox。用户角色变更同理。明确两个完成条件：**策略生效**指 outbox `authz.reload` 投递成功、各实例版本号对齐；**会话失效**指 security_version 已提交，此后旧 token 立即被拒绝。
- **验收**：给角色移除某菜单后，持有该角色的用户旧 token 调用接口返回 401，重新登录后无法访问被移除的接口（403）。`UserIDs` mock 出错时，角色更新接口返回失败，数据库没有改动。
- **工作量**：M　**归属**：BE

**X-1 前端配套**（不单独编号，随 1-C 交付）：
- 401 响应带上后端新增的错误码 `session_revoked`（区别于 `token_expired`）；`src/app.tsx:96-99` 的过期处理据此提示「您的会话已被撤销，请重新登录」，跳转逻辑和 X-3 合并（阶段二）。
- F-17（已在 1-A）保证会话被撤销后「退出登录」不会卡死。

---

#### 1-D 交叉主题 X-5：权限一致性

##### BE-P1-04 策略重载失败会让已提交的操作报失败（P1）
- **位置**：`server/internal/platform/authz/service.go:80-110`；`server/internal/modules/system/menu/service.go:57-74`；`server/internal/modules/system/role/service.go:74-95`
- **方案**：菜单和角色写操作在事务中写入 outbox `authz.reload`。提交后，本实例在 `AfterCommit` 中先同步 reload 内存 enforcer（Casbin 内存策略不变）；`Redis.Incr` 和 `Publish` 交给 outbox worker，失败就重试，**不影响已经返回给客户端的 200**。其他实例在授权检查时发现 `authz:version` 比本地新，就同步拉取一次（加 singleflight 防抖），现有的定时校准保留作为兜底。
- **验收**：Redis 的 `INCR` 被 mock 为失败时，`PUT /roles/:id` 仍返回 200，outbox 中有待重试记录；Redis 恢复后，第二个实例在一次授权检查内拿到新策略。`go test ./internal/platform/authz/...` 通过。
- **工作量**：M　**归属**：BE

##### F-05 角色状态开关回写整条记录（P1，需后端确认）
- **位置**：`src/pages/system/role/index.tsx:112-121`、`:195`、`:265`
- **方案**：
  - BE：新增 `PUT /roles/:id/status`，请求体只有 `{status}`，DTO 手写 `Validate()`，参照 `/users/:id/status`；在 Casbin 种子策略和 API 清单里登记该接口。
  - FE：`RoleStatusSwitch` 改为调用新接口；编辑弹窗打开时先 `GET /roles/:id` 取完整详情（包括 `org_ids`），详情加载失败时禁止保存。
- **验收**：对一个 `custom_org` 角色切换启停后，`GET /roles/:id` 中的 `org_ids` 不变；打开编辑但不改动直接保存，`org_ids` 也不变。
- **工作量**：M　**归属**：FE+BE

##### F-06 菜单授权树勾选语义有歧义（P1，需后端确认）
- **位置**：`src/pages/system/role/index.tsx:279`、`:306-308`、`:345-350`
- **方案**：统一契约为「**后端存显式集合，包含祖先节点**」：
  - FE：保持 Tree 联动，提交 `[...checked, ...halfChecked]`；回显时只把**叶子节点**放进 `checkedKeys`，父节点由 antd 自动算出半选或全选。
  - BE：角色菜单授权的 `Validate()` 或 service 中自动补全祖先目录 id（服务端兜底，防止其他客户端漏传），并拒绝不存在的 id。
- **验收**：只勾选目录 A 下 3 个子菜单中的 1 个并保存，`GET /roles/:id` 的 `menu_ids` 包含该子菜单和目录 A，不包含另外 2 个子菜单；重新打开抽屉时只有这 1 个子菜单是勾选状态，A 为半选。
- **工作量**：M　**归属**：FE+BE

##### F-07（连带 F-77）前端路由没有访问控制（P1）
- **位置**：`config/routes.ts:2-7`、`:34`；`src/access.ts:11-16`；`src/services/access.ts:12`
- **方案**：
  1. 先修 F-77：`access.ts` 直接复用 `services/access.ts`；`canMenus` 改名为 `hasPermission`，统一支持 `*` 通配。
  2. `access.ts` 新增 `canPath: (route) => canPath(profile, route.path)`，判断依据是后端下发的菜单 path 集合；`/dashboard`、`/account/*`、`/403`、`/404` 对所有已登录用户放行。
  3. `protectedRoute` 加上 `access: 'canPath'`。
  - 注意：前端守卫只用于改善体验、减少入口暴露，**真正的鉴权仍然是后端的 RequireAuth + Casbin**，不能因为加了前端守卫就放松后端。
- **验收**：用只有「用户管理」菜单的账号直接访问 `/system/roles`，渲染 403 页，且没有发出 `/roles` 请求；admin（`*`）访问所有页面正常，`npm run e2e` 全部 PASS。
- **工作量**：S　**归属**：FE

---

#### 1-E 交叉主题 X-2：下载鉴权

##### F-02 文件下载链接不带鉴权（P0）
- **位置**：`src/pages/infrastructure/file/index.tsx:100`；`src/services/request.ts:4-6`、`:79`、`:108-110`
- **方案**：统一设计见第 4 节 X-2，采用「**一次性不透明下载票据**」：
  - BE：新增 `POST /files/:id/download-ticket`，走正常的 RequireAuth + Casbin 鉴权，并校验 `scan_status` 不为 `infected`/`pending_scan`。生成 32 字节随机票据，写入 Redis `dl:{ticket} → {tenant_id,user_id,file_id}`，TTL 60s。`GET /files/:id/download?ticket=` 用 `GETDEL` 一次性消费票据，并校验 `file_id` 是否一致；这个路由不要求 Bearer，但要求票据有效。请求日志中间件对 `ticket` 参数做脱敏。
  - FE：下载按钮先调 `apiRequest('/files/:id/download-ticket')`，再用 `window.open(`${BASE}/files/${id}/download?ticket=...`)` 触发下载；去掉硬编码的 `/api/v1`。
- **验收**：
  - 页面上点「下载」，浏览器正常保存文件。
  - `curl -i "$API/files/1/download"` 返回 401；同一个 ticket 第二次使用返回 401；61 秒后使用返回 401。
  - 请求日志表中看不到 ticket 明文。
  - `npm run e2e:api` 新增上述断言后通过。
- **工作量**：M（FE S + BE M）　**归属**：FE+BE

---

#### 1-F 交叉主题 X-4：MFA 绑定流程

##### F-03 MFA 首登绑定（enroll）无法完成（P0）
- **位置**：`src/pages/user/login/mfa.tsx:59`、`:85`、`:89-103`；`src/pages/user/login/index.tsx:95-101`；`src/services/request.ts:61`
- **方案**：
  - BE（先确认是否已有接口，没有就新增）：`POST /auth/mfa/enroll/setup`，入参为 challenge token，返回 `{secret, otpauth_url}`；`POST /auth/mfa/enroll/confirm`，入参为 challenge token + code，返回 `LoginResult`（含 `recovery_codes`，只返回这一次）。challenge token 是 Redis 中的不透明值，有短 TTL，`enroll` 类型只能用于这两个接口。
  - FE：`challenge.type === 'enroll'` 时，先调 setup，用 antd `QRCode` 渲染 `otpauth_url`，同时展示可复制的密钥，然后提交动态码；成功后弹出恢复码 Modal（和 F-27 共用 `<RecoveryCodesModal>`），用户勾选「已妥善保存」后才能进入系统；challenge token 缺失时跳回登录页（顺带修 F-59 的一部分）。
- **验收**：管理员为某用户开启强制 MFA，该用户首次登录看到二维码，用 TOTP 应用扫码后输入动态码即可登录，并看到恢复码；之后再登录走 `verify` 流程。新增 `tests/e2e/mfa-enroll.cjs`，在 Node 中用 `crypto` 计算 TOTP，自动完成整个流程。
- **工作量**：L（FE M + BE M）　**归属**：FE+BE

##### F-27 账户安全页 MFA 绑定体验不完整（P1）
- **位置**：`src/pages/account/security/index.tsx:86`、`:107-117`、`:185`
- **方案**：用 `QRCode value={setup.otpauth_url}`；确认绑定后如果返回了 `recovery_codes`，就弹出 `<RecoveryCodesModal>`，支持复制和下载 `.txt`，关闭前二次确认。BE 确认 confirm 接口返回恢复码（与 F-03 的 confirm 共用同一个生成逻辑），并且绑定后按 BE-P1-06 撤销其他会话。
- **验收**：账户安全页绑定后能看到二维码和恢复码弹窗；页面上显示的「恢复码剩余」数量与弹窗中码的数量一致。
- **工作量**：M　**归属**：FE+BE

##### F-26 解绑外部身份无确认（P1）
- **位置**：`src/pages/account/security/index.tsx:125-139`
- **方案**：FE 用 `Popconfirm` 包住「解绑」。BE 在 `DELETE /auth/oidc/:provider/link` 中判断：如果该用户没有本地密码，且这是唯一的外部身份，就返回 `409 last_login_method`，FE 显示对应提示。
- **验收**：点「解绑」先弹出确认；对纯 SSO 账号解绑最后一个身份时接口返回 409，页面提示「这是唯一的登录方式，无法解绑」。
- **工作量**：S（FE S + BE S）　**归属**：FE+BE（「是否允许纯 SSO 账号存在」的策略见第 6 节）

---

#### 1-G 运维端点

##### BE-P1-09 运维端点可能对外暴露（P1）
- **位置**：`server/internal/app/app.go:246-275`
- **方案**：
  1. 配置校验（手写 `Validate()`）：`metrics.addr` 和 `pprof.addr` 默认为空或 `127.0.0.1:*`；如果配置成非回环地址，必须同时设置 `ops.auth_token`（Bearer，常量时间比较），否则启动时报错退出。
  2. pprof 默认关闭，并且不再挂载 `http.DefaultServeMux`，改为显式注册 `net/http/pprof` 的各个 handler 到独立 mux。
  3. 生产环境（`env=prod`）禁止开启 pprof，除非显式设置 `pprof.allow_in_prod=true`。
- **验收**：配置 `metrics.addr=0.0.0.0:9090` 且不设 token 时，`go run ./cmd/server` 启动失败并给出明确错误；设置 token 后，`curl :9090/metrics` 返回 401，带 token 时返回 200。`go test ./internal/app/... -run Ops` 通过。
- **工作量**：S　**归属**：BE

---

### 阶段二：其余 P1（可用性 > 体验）

前提：先完成两个公共基础件。**2-0a** 改造 `apiRequest` 的错误与解析逻辑（F-09）以及 `TablePage` 统一注入 `onRequestError`（F-10）；**2-0b** 新增 `src/utils/query.ts` 中的 `buildPageQuery(params, keys, transforms?)`。之后的查询类条目都基于它们实现。

#### 2.1 可用性

| 编号 | 文件:行号 | 修复方案 | 验收标准 | 量 | 归属 |
|---|---|---|---|---|---|
| F-09 | `src/services/request.ts:90`、`:114-119` | 先判断 `content-type` 是否包含 `application/json`，不是就抛 `服务异常（HTTP {status}）`；对空 body（含 204）返回 `undefined`；`fetch` 的 TypeError 统一转成「网络异常，请稍后重试」。和 BE-P2-01 的契约决定配合（见 X-7） | 用 Nginx 或 mock 返回 502 HTML 时，toast 显示「服务异常（HTTP 502）」而不是 `Unexpected token '<'`；断网时提示「网络异常」 | S | FE |
| F-10 | `src/components/TablePage.tsx:29-33`；api `:137`、position `:116`、operation-log `:24`、login-log `:31`、request-log `:33`、dictionary `:164`、file `:138`、job `:199` | `TablePage` 默认注入 `onRequestError: (e) => message.error(errorMessage(e))`，调用方可以覆盖；同时引入 F-67 的 `errorMessage` 工具函数 | 把任一列表接口 mock 为 500，页面弹出错误提示，而不是静默显示「暂无数据」 | S | FE |
| F-08（连带 F-79、F-80） | `src/pages/user/login/index.tsx:69-70`、`:112`；`src/pages/user/login/mfa.tsx:68`；`src/app.tsx:44-50`、`:96-99` | 交叉主题 X-3，统一设计见第 4 节 | 见 X-3 验收 | M | FE |
| F-11 | `src/pages/system/api/index.tsx:92-99`、`:137-148`；`src/pages/system/position/index.tsx:70-78`、`:116-125` | 用 `buildPageQuery` 透传 `status`；BE 确认 `/apis` 和 `/positions` 的列表 DTO 支持 `status`，不支持就补上（手写 `Validate()`，只允许枚举值） | 选择「停用」后查询，结果只包含停用的记录；请求 URL 中带 `status=` | S | FE+BE |
| F-12 | `src/pages/system/operation-log/index.tsx:10`、`:12`、`:24-35`；`src/pages/system/request-log/index.tsx:11`、`:33-42` | 透传 `action`、`request_id`；BE 确认日志列表 DTO 支持这两个参数，`request_id` 用精确匹配并走索引 | 输入一个已知的 request_id，结果只包含这一条 | S | FE+BE |
| F-13 | `src/pages/infrastructure/dictionary/index.tsx:13-24`、`:169` | 把 `code/name/status` 映射进 query；BE 不支持的列设 `search: false` | 按编码查询能得到预期结果；查询表单中不存在不生效的字段 | S | FE+BE |
| F-14 | `src/pages/infrastructure/job/index.tsx:20-41`、`:199-206` | 同 F-13；`target/cron` 如果后端不支持就关闭查询 | 同上 | S | FE+BE |
| F-15 | `src/pages/infrastructure/file/index.tsx:18-24`、`:38-43`、`:143-145` | 扫描状态和来源改成 `valueEnum` 下拉，删除 render 中重复的中文映射 | 查询表单出现「扫描状态」下拉，选「已隔离」后请求中是 `scan_status=infected` | S | FE |
| F-20 | `src/pages/system/user/index.tsx:77`、`:82`；`src/pages/system/menu/index.tsx:90`；`src/pages/system/role/index.tsx:273` | BE 新增轻量的 `GET /{roles,positions,apis}/options?keyword=&ids=`，返回 `{id,label,status}`，最多 50 条，`ids` 用于回显已选项；FE 改成 `ProFormSelect` 远程搜索 + `debounceTime`，默认不显示停用项，但已选中的停用项仍回显 | 造 150 条 API 数据，编辑一个关联了第 120 条 API 的菜单，回显的是名称而不是裸 id，保存后关联不丢失 | M | FE+BE |
| F-23 | `src/pages/system/menu/index.tsx:75-81`、`:221-227` | `ProFormTreeSelect` 加 `params={{ type }}`；类型改变时 `setFieldValue('parent_id', undefined)`；`toParentOptions` 改为先递归、再判断 | 把类型从「按钮」改成「目录」后，上级字段被清空，可选项刷新 | S | FE |
| F-22 | `src/pages/system/menu/index.tsx:348`、`:396` | 行内按钮改为「新建子项」，打开表单时预填 `parent_id: record.id`；`button` 类型的行隐藏该按钮 | 在目录行点「新建子项」，表单中上级已预填为该目录 | S | FE |
| F-28 | `src/pages/infrastructure/job/index.tsx:66-68` | `params_json` 加 JSON.parse 校验器；Cron 表达式加格式校验（BE 的 `Validate()` 也要做相同校验，以后端为准） | 输入 `{a:1}` 时前端提示「不是合法 JSON」，后端直接调接口返回 400 | S | FE+BE |
| F-29 | `src/pages/infrastructure/dictionary/index.tsx:34-54`、`:189-234` | 字典项增加「编辑」和「删除」（删除带 Popconfirm），复用新增表单；BE 确认 `PUT/DELETE /dict-items/:id` 存在并且会触发缓存失效 | 能编辑和删除字典项，读取接口立即返回新值 | M | FE+BE |
| F-30 | `src/pages/Welcome.tsx:39-41` | 递归统计树节点数 | 1 个根组织下挂 3 个部门时显示 4 | S | FE |
| F-33 | `src/pages/system/operation-log/index.tsx:6-15`；`src/services/types.ts:153-154` | 增加「目标 ID」列和「详情」Drawer，格式化展示 `detail_json`；与 BE-P2-02 的 result 字段一起展示（X-8，后端字段在阶段三落地，前端先兼容字段缺失） | 点「详情」能看到格式化的 JSON | S | FE |
| F-34 | operation-log `:14`、login-log `:21`、request-log `:23` | 增加 `dateTimeRange` 查询项，通过 transform 转成 `start_at/end_at`（ISO8601）；BE 列表 DTO 的 `Validate()` 校验时间格式、`start<=end`、跨度不超过 90 天 | 选择一个时间段后，结果都落在该区间内；跨度超过 90 天时返回 400 并在页面提示 | M | FE+BE |
| F-31 | `src/hooks/useTableScroll.ts:34-37`、`:48-49` | 短期方案：同时 `observe` 搜索区和工具栏节点。长期方案（F-36）放在阶段三 | 展开高级搜索后，分页仍然可见，不会被裁掉 | S | FE |

#### 2.2 体验

| 编号 | 文件:行号 | 修复方案 | 验收标准 | 量 | 归属 |
|---|---|---|---|---|---|
| F-32 | dictionary `:107/:121/:159`、file `:106/:133`、job `:122/:136/:137/:155/:194`、security `:73`、mfa `:100` | 统一改为 `<Button type="link" size="small">` | 在这些页面上能用 Tab 键聚焦到所有操作，按 Enter 触发 | S | FE |
| F-35 | api `:164-169`、org `:186-191`、position `:141-146`、AvatarDropdown `:49-53`；参照 user `:175-184` | 抽出 `<EntityModalForm>`，统一 `layout/labelCol/width/top`，并挂上 `.app-form-modal` 类名（为 F-42 收窄样式作用域做准备）；各页面迁移过去 | 相邻菜单的新建弹窗标签位置、宽度、垂直位置一致 | M | FE |
| F-19 | `src/services/menu.tsx:1`、`:9-10` | 建立图标白名单映射 `ICONS`，菜单表单的图标字段改成从白名单下拉选择（同时解决 F-74） | `npm run build` 后，首屏 chunk 中不再包含整个图标库（对比构建产物体积，至少减少 300KB 级别）；菜单图标显示正常 | S | FE |

---

### 阶段三：P2 backlog（按主题归组）

| 主题 | 条目 | 处理方向 |
|---|---|---|
| T1 表格高度方案收敛 | F-36、F-37、F-38、F-39、F-40、F-41 | 只保留一套方案：容器高度由 CSS 或 JS 二选一，表体交给 flex；分页高度改为实时测量；样式只作用于项目自有类名；锁定 pro-components 版本 |
| T2 全局样式与资源 | F-42、F-43、F-44、F-45 | `.ant-modal-body` 限高收窄到 `.app-form-modal`；`maxWidth` 改加在弹窗本身；清理脚手架遗留样式；CDN 字体和图片本地化（**保留 AlibabaSans 字体族名**，见风险 R-3） |
| T3 视觉与交互一致性 | F-46、F-47、F-48、F-49、F-50、F-51、F-52、F-53、F-54、F-55、F-56、F-57、F-58 | 抽 `<DeleteConfirm>`、`<StatusSwitch>`、`formatBytes`；统一操作列、提示文案和枚举中文化；403/404 页中文化。F-46 默认**删除死参数**，不恢复标题（见第 6 节） |
| T4 加载态 / 空态 / 反馈 | F-59、F-60、F-61、F-62、F-63、F-64、F-65、F-66 | 加 loading 状态；危险或批量操作加确认；禁止停用当前登录用户自己；F-59 和 F-62 的部分内容已随 F-03、F-16 提前修复 |
| T5 前端代码质量 | F-67、F-68、F-69、F-70、F-71、F-72、F-73、F-74、F-75、F-76、F-78、F-81、F-82 | 抽出 `utils/error.ts`、`utils/query.ts`、`utils/tree.ts`、`constants/status.ts`；合并重复类型；每行一个 ModalForm 改为页面级单实例；`apiRequest` 支持 `signal` 和 15s 超时（AbortError 不能变成未捕获异常）；租户代码移到 `src/features/tenant/` 隔离，**不删除后端租户能力** |
| T6 后端契约与治理 | BE-P2-01、BE-P2-03、BE-P2-04、BE-P2-05 | P2-01：**保持 200 + envelope**，函数改名为 `OKNoData`，并在 OpenAPI 中写明（见 X-7）；P2-03：字典失效改为版本化 cache key + outbox `dict.invalidate`，失效失败计入指标；P2-04：租户连接池加上限和 LRU、闲置关闭（单租户模式下优先级低）；P2-05：检查 `RowsAffected==0` 时返回 NotFound |
| T7 审计质量（X-8） | BE-P2-02、（F-33 已在阶段二） | `operation_logs` 增加 `result`（attempted/denied/succeeded/failed）和 `status_code` 字段，`tenant_id/user_id` 允许为 NULL（版本化 SQL 迁移）；未认证请求不再归到 tenant 1；RLS 对 NULL 租户行的可见性需要决策（见第 6 节） |

已提前处理的 P2：F-77（随 F-07 进入阶段一）、F-79 和 F-80（随 F-08 进入阶段二 X-3）。

---

## 4. 交叉项（前后端统一设计）

### X-1 会话撤销可靠性
- **涉及**：BE-P1-01、02、03、05、06、07、08、10；F-17、F-25；`src/app.tsx:96-99`
- **根因**：数据库事务和 Redis 副作用之间没有协调；撤销依赖逐条删除 Redis key；失败被吞掉。
- **统一设计**（不透明 Token 保持不变，C1）：
  1. **安全版本号**：`users.security_version` 和 `tenants.security_version`（版本化 SQL 迁移）。签发 access token 时，Redis 中的 claims 记录 `user_sv/tenant_sv`；`Authenticate` 将其与 `sv:user:{id}`、`sv:tenant:{id}` 比较，这两个缓存 TTL 60s，缓存未命中时回源数据库。Refresh 时直接和数据库比较。
  2. **所有安全事件都走同一个事务**：改密、MFA 启用或重置、角色或权限变更、租户禁用、管理员撤销会话，都在 `uow.Do` 中完成「状态变更 + 版本号 +1 + 批量 UPDATE 撤销会话和 refresh tokens + 写 outbox」。
  3. **Redis 写入**：签发用 Lua 原子执行 SET + SADD；清理走 outbox `session.purge_redis`，可重试。提交后尽力立即刷新 `sv:*`，失败时最长 60s 的窗口由版本缓存 TTL 兜底。
  4. **可观测**：增加指标 `session_revoke_pending`、`outbox_failed_total`，不再只打 warning 日志。
  5. **前端**：401 区分 `session_revoked` 和 `token_expired` 并给出提示；退出登录无论成败都清理本地状态（F-17）；高影响的撤销操作必须确认（F-25）。
- **验收（整体）**：在 `tests/e2e/api-flow.cjs` 中新增「登录 → 改密 → 旧 token 访问 `/auth/me` 返回 401」「登录 → logout → 旧 token 返回 401」。

### X-2 下载鉴权
- **涉及**：F-02（前端）+ 后端文件下载路由
- **为什么不只修一边**：只在前端用 `fetch` 拿 blob，大文件会整体占用内存，也无法使用浏览器原生的下载进度；只在后端放开 Cookie 鉴权，会破坏「Access Token 只存内存」的约束（C1），还会引入 CSRF 面。
- **统一设计**：一次性不透明票据，存在 Redis，TTL 60s，`GETDEL` 消费，绑定 user/tenant/file；签发票据时走 Casbin；下载路由只认票据；请求日志对票据脱敏。不使用 JWT 或任何签名 URL。
- **验收**：见 F-02。

### X-3 登录重定向丢失
- **涉及**：F-08（P1）、F-79（P2）、F-80（P2）；`src/app.tsx:44-50`、`:96-99`；`src/pages/user/login/index.tsx:69-70`、`:112`；`src/pages/user/login/mfa.tsx:68`
- **统一设计**：
  1. 新增 `src/utils/redirect.ts`：`buildLoginUrl(current)` 和 `safeRedirect(raw)`。`safeRedirect` 只接受以 `/` 开头、不以 `//` 开头、不含 `\`、不指向 `/user/login` 的路径，其余情况返回 undefined。
  2. 三个入口（`onPageChange`、401 过期处理、登录或 MFA 提交）都用 `history.replace(buildLoginUrl(...))`，不再用 `window.location.assign` 整页刷新。
  3. 登录成功后的跳转顺序：`safeRedirect(redirect)` → `firstMenuPath` → `/dashboard`。在 MFA 流程中，redirect 存进 sessionStorage 透传，用完即删。
  4. 登录页的重定向 effect 和 `onPageChange` 只保留一处。
  5. 后端配合：401 错误码区分 `session_revoked` 和 `token_expired`（X-1），前端据此显示不同提示，两种情况都保留 redirect。
- **验收**：未登录时访问 `/system/roles?page=2`，跳到 `/user/login?redirect=%2Fsystem%2Froles%3Fpage%3D2`，登录后（包括经过 MFA 的情况）回到原地址；`?redirect=//evil.com` 时回退到首个菜单；没有任何菜单的账号登录后进入 `/dashboard`。

### X-4 MFA 绑定与恢复
- **涉及**：F-03（P0）、F-27、F-16、F-26（P1）、F-59（P2，部分）、BE-P1-06
- **统一设计**：后端提供 challenge token 驱动的 enroll setup/confirm 接口；无论是首登绑定还是账户安全页绑定，都共用同一个恢复码生成逻辑和前端 `<RecoveryCodesModal>`；绑定成功后按 X-1 提升版本号、撤销其他会话；PromptModal 防止重复提交，避免动态码被判重放。
- **验收**：见 F-03 和 F-27；新增 `tests/e2e/mfa-enroll.cjs`。

### X-5 权限一致性
- **涉及**：F-05、F-06、F-07、F-21、F-77；BE-P1-04、BE-P1-05
- **统一设计**：
  - 后端是唯一真源：角色状态有独立接口；菜单授权存显式集合（包含祖先节点），服务端负责补全；策略 reload 走 outbox，并且不影响业务结果；权限变更会提升相关用户的 security_version。
  - 前端只负责改善体验：路由守卫基于后端下发的菜单 path；所有权限判定统一走 `services/access.ts`，支持 `*` 通配；详情或依赖数据加载失败时禁止保存。

### X-6 查询契约对齐
- **涉及**：F-11、F-12、F-13、F-14、F-15、F-20、F-34、F-76；BE-P2-05
- **统一设计**：后端为每个列表接口列出它支持的查询参数，写进 OpenAPI，DTO 用手写 `Validate()` 校验；前端用 `buildPageQuery` 白名单映射，后端不支持的列一律设 `search: false`。新增 options 接口，解决下拉选项被截断的问题。

### X-7 响应与错误契约
- **涉及**：F-09、F-10、BE-P2-01
- **决策**：**不改为 HTTP 204**。原因：`frontend/tests/e2e/api-flow.cjs:71` 断言 logout 返回 200，前端 `request.ts:90` 也假定响应有 body。后端只把 `NoContent` 改名为 `OKNoData`，并在 OpenAPI 中明确为 200 + envelope；前端 F-09 同时兼容空 body 和 204，为以后可能的契约调整留出余地。

### X-8 审计可信度
- **涉及**：F-33（P1，阶段二）、BE-P2-02（P2，阶段三）
- **统一设计**：前端先上线详情 Drawer，并兼容 `result` 字段缺失；后端完成迁移后，前端在列表中增加「结果」列（valueEnum：尝试/拒绝/成功/失败）。

---

## 5. 风险与回归

E2E 文件实际位于 `frontend/tests/e2e/smoke.cjs`（`npm run e2e`）和 `frontend/tests/e2e/api-flow.cjs`（`npm run e2e:api`）。

| # | 修复项 | 可能打破的断言 | 应对 / 需要同步更新的测试 |
|---|---|---|---|
| R-1 | F-07 路由守卫 | smoke.cjs:57-77「页面可访问 …」共 8 条。如果 F-77 没有同时修，admin 的 `*` 权限不会被识别，所有页面都会变成 403；`/dashboard` 和 `/account/security` 如果不在放行名单里也会失败 | F-07 必须和 F-77 同时提交；放行 `/dashboard`、`/account/*`；在 smoke 中新增「低权限账号访问 `/system/roles` 渲染 403」用例（需要种子数据中有低权限账号，通过环境变量 `E2E_LIMITED_USERNAME` 传入） |
| R-2 | F-04 目录过滤 | smoke.cjs:45「菜单无租户相关入口」。修好之后，原来因为没有 path 而被意外隐藏的租户目录或菜单可能重新出现 | `menu.tsx` 中按单租户模式显式过滤租户菜单；修复前先核对种子菜单数据；smoke 中「后端动态菜单渲染」的数量断言不受影响 |
| R-3 | F-45 CDN 资源本地化 | smoke.cjs:32-33「官方字体生效」用正则匹配 `AlibabaSans` | 本地化时 `@font-face` 的 `font-family` 名称保持 `AlibabaSans`；如果决定去掉该字体，就同步删除这条断言 |
| R-4 | F-46 TablePage 标题 | smoke.cjs:85「表格页无标题行」要求 `.ant-page-header-heading` 数量为 0；最近的提交 0689b59 刚刚去掉了标题行 | 本计划默认**删除死参数**，不恢复标题，断言保持不变；如果产品决定恢复标题，就同步把断言改成 `=== 1` |
| R-5 | F-08 / X-3 重定向 | smoke.cjs:38 只断言「离开 `/user/login`」，不受影响 | 新增用例：未登录时访问 `/system/roles` → 登录 → 断言 URL 是 `/system/roles` |
| R-6 | BE-P2-01 响应契约 | api-flow.cjs:71 断言 logout 返回 200；`request.ts:90` 依赖 body | 按 X-7 保持 200，不改 204 |
| R-7 | X-1 安全版本号 | api-flow.cjs 全程只登录一次，不受影响；但如果 `Authenticate` 的版本缓存回源出错，所有接口都会变成 401 | 新增「改密后旧 token 返回 401」「logout 后旧 token 返回 401」；后端增加 `go test -race` 并发撤销用例；上线前在预发布环境压测 `Authenticate` 的延迟（多了一次 Redis GET，可以考虑用 pipeline 合并） |
| R-8 | BE-P1-09 运维端点 | 如果本地或 E2E 环境的配置把 metrics 监听在 `0.0.0.0`，后端会拒绝启动，E2E 前置条件失败 | dev 配置改为 `127.0.0.1`，或者在 dev 配置中设置 `ops.auth_token`；在 CI 启动脚本中验证 |
| R-9 | F-02 / X-2 下载 | smoke 不覆盖下载 | 在 api-flow 中新增 ticket 签发、下载、重放返回 401、无票据返回 401 的用例；在 smoke 的文件页新增「点击下载触发 download 事件」（Playwright `page.waitForEvent('download')`） |
| R-10 | F-03 / X-4 MFA | smoke 用的 admin 账号如果被开启了强制 MFA，登录会卡在 MFA 页 | E2E 的 admin 账号保持不开启 MFA；MFA 流程放到单独的 `mfa-enroll.cjs`，用独立的测试账号 |
| R-11 | F-82 请求超时与取消 | smoke.cjs:88「无未捕获前端异常」 | AbortError 和超时错误必须在 `apiRequest` 内部转换，不能冒泡成 `pageerror` |
| R-12 | F-10 / F-09 统一错误提示 | 列表页在权限不足时会多出 toast；smoke 不断言 toast | 无需改动，人工回归时注意不要出现重复的 toast（页面上自定义的 `onRequestError` 会覆盖默认值） |
| R-13 | BE-P1-10 / outbox 迁移 | 迁移失败会导致后端起不来，所有 E2E 都会失败 | 迁移在 CI 中执行 up → down → up；outbox 表要有 RLS 策略，避免单租户 RLS 测试失败 |
| R-14 | F-06 菜单授权语义 | 已有角色的 `menu_ids` 如果只存了父节点（旧语义），在新语义下回显会变少 | 写一个一次性的数据修正 SQL（版本化迁移）：把只存父节点的授权展开成叶子节点加祖先节点；上线前在预发布环境比对角色可访问菜单的前后差异 |

**每个阶段结束时的回归命令**：
```bash
# 前端
cd frontend && npm run typecheck && npm run lint && npm run build
# 后端
cd server && go vet ./... && go test -race ./...
# 端到端（先启动后端 8080 + 前端 8000）
cd frontend && E2E_BASE_URL=http://127.0.0.1:8080 npm run e2e:api && npm run e2e
```

---

## 6. 明确不做（超出本次范围或需要产品决策）

### 6.1 不做（受约束禁止）
- 不把 Access/Refresh Token 改成 JWT，也不引入签名 URL 或自包含令牌（C1）；下载票据和 challenge token 一律用 Redis 中的不透明随机值。
- 不引入 struct tag 验证器（如 go-playground/validator），所有新增 DTO 都手写 `Validate()`（C3）。
- 不使用 GORM AutoMigrate，所有表结构变更都用版本化 SQL（C4）。
- 不删除后端租户能力、租户 API 和 RLS；F-78 只在前端做隔离（C5）。
- 不把 Casbin 改成数据库实时查询或外部策略服务（C2）。

### 6.2 需要产品决策（决策前按括号中的默认值执行，或暂缓）
| 事项 | 来源 | 待决策问题 | 默认 |
|---|---|---|---|
| 表格页是否恢复页面标题 | F-46 | 恢复 PageContainer 标题，还是保持无标题（最近的提交 0689b59 刚去掉标题行） | 保持无标题，删除死参数 |
| 改密后是否保留当前会话 | BE-P1-02 | 改密后是撤销包括当前设备在内的所有会话，还是保留当前会话 | 全部撤销，前端引导重新登录 |
| 是否允许纯 SSO 账号解绑最后一个身份 | F-26 | 拒绝，还是要求先设置本地密码 | 拒绝（409） |
| 审计中未认证请求的 NULL 租户行由谁可见 | BE-P2-02 | RLS 下这些行仅对平台管理员可见，还是对所有租户管理员都不可见 | 暂缓迁移，阶段三再定 |
| 工作台内容扩充（快捷入口、最近操作） | F-60 | 工作台信息架构 | 本次只修加载态和权限态 |
| 字典项交互形态（Drawer 或主从分栏） | F-63 | 布局形态 | 暂缓，F-29 先在现有 Modal 中补编辑和删除 |
| 是否保留 AlibabaSans 字体 | F-45 | 品牌视觉 | 保留并本地化 |
| 手机号校验范围（是否支持国际号码） | F-75 | 业务覆盖地区 | 暂缓 |
| 定时任务「下次执行时间」预览 | F-28 | 体验增强 | 本次只做格式校验 |
| 租户连接池治理 | BE-P2-04 | 单租户模式下是否还需要按租户分库 | 单租户模式下暂缓，只记录上限配置需求 |
| 运维端点 mTLS 和反向代理认证 | BE-P1-09 | 属于部署侧职责 | 代码侧只做「默认 loopback + Token + 启动校验」 |
| outbox 演进为通用领域事件总线 | BE-P1-10 | 架构演进 | 本次只覆盖 `session.purge_redis`、`authz.reload`、`dict.invalidate` 三类事件 |
| CI 中对 handler/DTO 的 `Validate()` 做静态检查、路由鉴权测试 | 后端报告「正向观察」 | 工程化投入 | 列入后续工程化 backlog |
