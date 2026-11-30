# Keel 三个已知问题修复计划

> 只有计划，不改代码。执行团队：智能体团队[软件开发团队]，含**全栈工程师**（杂活、前端、多文件小改、联调）和**后端工程师**（迁移幂等、seed 删除边界、事务/测试等后端难活）。
> 依据：brief `tmp/agents/claude-three-issues.md` 中已查明的事实，另补充核对了 `frontend/src/app.tsx`、`frontend/src/services/menu.tsx`、`server/internal/app/seed.go`、`server/internal/app/app.go`、`server/migrations/000001_core.up.sql`，以及依赖 `BaseMenu.js` 第 191-293 行。
> 本次会话只有 Read 工具，没有 Grep/Glob，所以凡是需要全仓检索的地方，都写成了执行者第一步要跑的检索命令（见各任务的“前置检索”）。

---

## 问题 1：顶栏弹出的二级菜单不显示图标

### 1.1 根因结论（证据）

| 证据 | 结论 |
| --- | --- |
| `node_modules/@ant-design/pro-components/es/layout/components/SiderMenu/BaseMenu.js:212`：`const hasIcon = level === 0 \|\| isGroup && level === 1;` | 只有 level=0 的项，或 group 模式下的 level=1 项会渲染图标 |
| 同文件 `:213`：`const icon = !hasIcon ? null : getIcon(item.icon, …)` | 顶栏弹出层里的 level=1 叶子项，icon 被强制置为 null |
| 同文件 `:224-231`：icon 外层 span 带 `display: defaultIcon === null && !icon ? 'none' : ''` | 和 DOM 实测吻合：`ant-pro-base-menu-horizontal-item-icon` 是 `display:none`，里面是空 anticon |
| 同文件 `:270-285`：`menuItemRender(renderItemProps, defaultItem, this.props)`，其中 `renderItemProps = { ...item, … }` | **关键**：`menuItemRender` 的第一个参数**仍然带着 `item.icon`**（即 `services/menu.tsx` 生成的 ReactNode）；第三个参数是 BaseMenu 的 props，里面有 `mode`、`baseClassName`、`hashId`、`collapsed` |
| `frontend/src/app.tsx:27-34`：现有 menuItemRender 只用 `<Link>` 包住 `dom` | 自定义入口已经有了，在这里补图标就行，不需要改数据层 |
| `frontend/src/services/menu.tsx:30,39`：每个节点都有 `icon: menuIcon(menu.icon)` | 数据完整。后端 `/auth/me` 的 icon 也完整（brief 已确认） |

结论：问题出在组件库的设计限制，前后端数据都没问题。`menuItemRender` 能直接拿到 `item.icon` 和渲染上下文，是改动面最小的切入点。

> 注意：提交 `51721a1`「menuItemRender 按 path 反查图标前置」已经被 `33e13bb` 回滚。**执行者动手前必须先看 `git show 51721a1` 和 `git show 33e13bb` 的提交说明，弄清楚当时为什么回滚**（样式错位？侧栏重复图标？面包屑/折叠异常？），并在 PR 描述里说明新方案怎么避开那个问题。下面的方案相对该版本做了三处改进：① 不按 path 反查，直接用 `item.icon`；② 用 `menuProps.mode === 'horizontal'` 并排除顶层项来限定范围，不影响侧栏和一级菜单；③ 按 BaseMenu 原样的 DOM 结构和类名（含 `hashId`）重建节点，而不是在 `dom` 外面再塞一个图标。

### 1.2 方案评估与选定

| 方案 | 结论 | 理由 / 风险 |
| --- | --- | --- |
| **(a′) menuItemRender 内重建带图标的标题节点（推荐）** | ✅ 选定 | 用公开 API，不改依赖；`item.icon` 现成可用；限定 `horizontal` 且非顶层项，影响面可控。风险是 BaseMenu 类名结构如果随版本变化，样式会退化（但不会崩溃），所以要锁定 pro-components 版本并加 e2e 断言 |
| (a) 按 path 反查菜单树，在 `dom` 前面插图标 | ❌ 否决 | 已被回滚。反查多余（item 本身就带 icon）；在 `dom` 外面插节点会破坏 `-item-title` 的 flex 布局和文字截断，侧栏 inline 模式下也可能出现重复图标 |
| (b) subMenuItemRender / 自定义 SubMenu 渲染 | ❌ 否决 | `subMenuItemRender` 只作用于**有子节点的目录标题**，管不到弹出层里的叶子项，解决不了这次的问题 |
| (c) 全局 CSS 强制 `display` + 数据注入 | ❌ 否决 | `icon` 已经是 `null`，DOM 里根本没有图标节点，CSS 无从显示；如果改走伪元素或 data-attr 注入，需要维护一份图标名到字形的映射，又脆又难维护 |
| (d) menuDataRender 输出“已含 icon”的 ReactNode（比如把图标拼进 `name`） | ❌ 否决 | 闸门是 `hasIcon`，和数据形态无关，图标照样被置空；把图标拼进 `name` 会污染面包屑、页签/文档标题、菜单搜索和 `getMenuTitleSymbol` |
| (e) `menu.type = 'group'` | ❌ 否决 | 会改变整个菜单交互（分组标题不能点、不能折叠），与后台目录语义不符 |
| (f) patch-package 改 BaseMenu `:212` | ⏸ 备选 | 一行就能生效，但每次升级 pro-components 都要重新打补丁，还会影响侧栏多级菜单的显示（侧栏 level≥1 也会出图标）。仅当 (a′) 实测不可行时才启用，并且要限定 `mode === 'horizontal'` |

### 1.3 改动点清单

| 文件:行 | 改法 |
| --- | --- |
| `frontend/src/app.tsx:25-34` | 在 `layout` 闭包里先算出 `menuData = buildMenuRoutes(initialState?.profile?.menus ?? [])`，`:69` 的 `menuDataRender` 复用它；再算出 `topLevelPaths = new Set(menuData.map(m => m.path))`。把 `menuItemRender` 改成 `(item, dom, menuProps) => { const content = renderMenuItemContent(item, dom, menuProps, topLevelPaths); return item.path ? <Link to={item.path} prefetch>{content}</Link> : content; }`。**Link 包裹逻辑保持不变** |
| `frontend/src/services/menu.tsx`（文件末尾新增导出） | 新增 `renderMenuItemContent(item, dom, menuProps, topLevelPaths)`：满足以下任一条件就原样返回 `dom`：① `menuProps?.mode !== 'horizontal'`（侧栏 inline/vertical 不受影响）；② `topLevelPaths.has(item.path)`（一级项本来就有图标，避免重复）；③ `!item.icon`；④ `item.isUrl`（外链走 BaseMenu 自己的分支）。否则按 BaseMenu `:217-238` 的结构重建：`<div className={clsx(\`${bc}-item-title\`, hashId)}><span className={clsx(\`${bc}-item-icon\`, hashId)}>{item.icon}</span><span className={clsx(\`${bc}-item-text\`, hashId, \`${bc}-item-text-has-icon\`)}>{item.name}</span></div>`，其中 `bc = menuProps.baseClassName`，`hashId = menuProps.hashId`。文案取 `item.name`（菜单的 `locale` 已经是 `false`，无需 intl） |
| `frontend/src/services/menu.tsx` 对应单测（若已有 `__tests__` 或 `*.test.tsx`，在原文件追加；没有就新建 `frontend/src/services/__tests__/menu.test.tsx`） | 覆盖四种情况：horizontal 非顶层项会补图标；顶层项原样返回；inline 模式原样返回；无 icon 原样返回 |
| 不改 | `frontend/src/constants/icons.ts`、后端菜单接口、`node_modules` |

前置核对（执行者先确认，不确认不动手）：
1. `BaseMenu.js` 中传给 `menuItemRender` 的第三个参数 `this.props` 里确实有 `mode`（`top` 布局下应为 `'horizontal'`）、`baseClassName`、`hashId`。在 dev 环境打一行 `console.log(menuProps.mode, menuProps.baseClassName)` 验证后删除。
2. `git show 51721a1`：看清当时被回滚的原因。

### 1.4 验收标准

- 命令：`cd frontend && npx tsc --noEmit` 退出码为 0；`cd frontend && npx vitest run src/services`（或 package.json 里实际的 test 脚本，比如 `npm test -- menu`）全部通过。
- 行为（`layout: 'top'` 下手工或用 e2e）：
  1. 悬停「系统管理」后，7 个子项都显示各自的图标（UserOutlined、TeamOutlined……），和后台菜单配置一致。
  2. 一级项图标没有重复（每个一级项的 `.anticon` 仍是 1 个）。
  3. 点子项能正常跳转（Link 生效，没有整页刷新），选中态高亮正确，面包屑文案没有混入图标。
  4. 切到 `layout: 'side'` / `'mix'`：侧栏二级菜单的表现和改动前完全一样（不新增图标）；折叠态首字母符号正常。
- DOM 断言（可写进 e2e）：`page.locator('.ant-menu-submenu-popup .ant-pro-base-menu-horizontal-item-icon .anticon svg')` 的数量 ≥ 7。

---

## 问题 2：导航种子数据改成版本化 SQL 迁移

### 2.1 根因与现状（证据）

| 证据 | 说明 |
| --- | --- |
| `server/internal/app/seed.go:37-53` | `seed()` 在一个事务里依次执行 `seedAdmin` → `seedMenusAndAPIs` → `seedDictionaries` → `seedJobs` |
| `seed.go:125-183` `seedMenusAndAPIs` | 从 `seed_data.go` 的 `apiSeeds` / `menuSeeds` 递归创建 sys_apis、sys_menus、sys_menu_apis，**并且**在 `:162-165` 给 super_admin 写 sys_role_menus |
| `seed.go:149`：`tx.Where(...code...).First(&menu)` 走 GORM 软删作用域 | 现状隐患：用户软删除的种子菜单，**每次启动都会被重新创建**。改成迁移后自然消除（迁移只执行一次） |
| `server/internal/app/app.go:80` `database.Migrate(...)` 在 `:153` `seed(...)` 之前 | 迁移先于 seed 的顺序**已由代码保证**，fresh 库上导航数据会先于 super_admin 授权落地 |
| `app.go:250` + `:367-395` `verifyRouteRegistry` | 每个受保护路由必须在 sys_apis 里有记录，否则启动失败。迁移必须覆盖**全部** `apiSeeds`，一条都不能漏 |
| `migrations/000001_core.up.sql:137` `uq_menu_code (tenant_id, code) WHERE deleted_at IS NULL`；`:154` `uq_api_method_path (tenant_id, method, path) WHERE deleted_at IS NULL`；`:160` sys_menu_apis 复合主键；`:167` sys_role_menus 复合主键 | 唯一约束是**部分索引**，所以 `ON CONFLICT` 必须写成 `ON CONFLICT (tenant_id, code) WHERE deleted_at IS NULL`，否则会报错 |
| `000001_core.up.sql:118,141` id 是 `GENERATED BY DEFAULT AS IDENTITY`；`:349-352` 显式 id 插入后执行了 `setval` | 现有风格是“显式 id + setval” |

### 2.2 关键设计决定：用自然键，不用显式 id

brief 建议“显式 id + ON CONFLICT DO NOTHING + setval”。经评估，**不采用显式 id**，原因如下：

- **已有库**（已经跑过 boot seed）里，菜单和 API 的 id 是序列按启动顺序分配的，和 dev 库导出的 id **不保证一致**；第三方用户也可能在中间手工建过菜单。显式 id 一旦撞上其他行，`ON CONFLICT (id) DO NOTHING` 会**静默跳过**，`parent_id` 和 `menu_apis` 也会接到错误的行上，造成导航错乱。
- 用自然键可以同时满足 fresh 库和已有库：菜单按 `(tenant_id, code)`，API 按 `(tenant_id, method, path)`，父菜单和关联关系都用**子查询按 code / method+path 反查 id**。这样也**不需要 setval**，因为 id 全部由 identity 自动生成，序列天然一致。

如果评审坚持要显式 id，必须同时做到：id 和 dev 导出一致；每张表插入后执行 `SELECT setval(pg_get_serial_sequence('<tbl>','id'), GREATEST((SELECT max(id) FROM <tbl>), 1), true);`；并且在已有库上先用 code 校验 id 一致，不一致时 `RAISE EXCEPTION`。复杂度明显更高，不推荐。

### 2.3 迁移文件规格（交给后端工程师）

**编号与命名**：`server/migrations/000015_seed_navigation.up.sql` / `000015_seed_navigation.down.sql`。前置检索 `ls server/migrations | sort | tail -3`，确认当前最大编号是 000014；如果期间有人合入了新迁移，就顺延编号。

**数据来源**：以 `server/internal/app/seed_data.go` 的 `apiSeeds` / `menuSeeds` 为**唯一真源**，逐项翻译成 SQL。dev 库（5439/keel）的导出只用来**核对行数**（sys_apis 73 / sys_menus 51 / sys_menu_apis 71）。两边对不上时，以 seed_data.go 为准，并在 PR 里列出差异（dev 库可能有手工改动）。前置检索 `grep -rn "INSERT INTO sys_apis\|INSERT INTO sys_menus\|INSERT INTO sys_menu_apis" server/migrations/`，确认 000002~000014 里有没有已经插过的同名记录；有就照样写，`NOT EXISTS` 会兜底，但要在 PR 里说明。

**up 语义（必须全部满足）**：
1. **整体包在一个事务里**（golang-migrate 的 postgres 驱动按文件执行，多语句文件本身就是一个隐式事务。保险起见，按现有迁移的习惯决定是否显式写 `BEGIN/COMMIT`，和 000001~000014 保持一致）。
2. **sys_apis**：`INSERT INTO sys_apis (tenant_id, method, path, name, group_name, status) SELECT 1, v.method, v.path, v.name, v.group_name, 'enabled' FROM (VALUES …) AS v(method, path, name, group_name) WHERE NOT EXISTS (SELECT 1 FROM sys_apis a WHERE a.tenant_id = 1 AND a.method = v.method AND a.path = v.path);`
   - `NOT EXISTS` **不加** `deleted_at IS NULL` 条件，也就是说软删过的 API 不会被复活，尊重用户的删除操作。但要注意：如果用户软删了某个仍有路由的 API，`verifyRouteRegistry` 本来就会失败，这是现状，不在本次范围。
3. **sys_menus：父先子后**。按**树的深度分层**插入，每层一条 `INSERT … SELECT … FROM (VALUES …)`：
   - 第 0 层：`parent_id = NULL`。
   - 第 N 层：`parent_id = (SELECT p.id FROM sys_menus p WHERE p.tenant_id = 1 AND p.code = v.parent_code AND p.deleted_at IS NULL)`，并加条件 `AND EXISTS (同一父查询)`。父菜单不存在或已被软删时，**跳过该子项**，不生成孤儿菜单。
   - 去重：`WHERE NOT EXISTS (SELECT 1 FROM sys_menus m WHERE m.tenant_id = 1 AND m.code = v.code)`，同样不过滤 deleted_at，不复活软删菜单。
   - 字段对齐 `seed.go:151-155`：`visible = (type <> 'button')`，`status = 'enabled'`，`type/code/name/path/component/perm_code/icon/sort` 照搬。
4. **sys_menu_apis**：`INSERT … SELECT 1, m.id, a.id FROM (VALUES (menu_code, method, path) …) v JOIN sys_menus m ON m.tenant_id = 1 AND m.code = v.menu_code AND m.deleted_at IS NULL JOIN sys_apis a ON a.tenant_id = 1 AND a.method = v.method AND a.path = v.path AND a.deleted_at IS NULL ON CONFLICT (tenant_id, menu_id, api_id) DO NOTHING;`（复合主键是完整约束，可以直接用 ON CONFLICT）。`apiSeeds` 的 `Key` 要先翻译成 method+path。
5. **不碰 sys_role_menus**。super_admin 角色由 Go seed 创建，fresh 库上迁移执行时它还不存在，所以授权留在 Go 侧（见 2.4）。
6. **不写 setval**，原因见 2.2。
7. 迁移末尾加自检（可选，推荐）：`DO $$ BEGIN IF (SELECT count(*) FROM sys_menus WHERE tenant_id = 1 AND code IN (<全部 code>)) < <N> THEN RAISE EXCEPTION 'navigation seed incomplete'; END IF; END $$;`。只检查“存在”（含软删），防止翻译时漏行。

**down 语义：no-op**。文件里只写注释 `-- data migration: irreversible by design; navigation rows may predate this migration (boot seed) and are referenced by sys_role_menus / user customizations.`，再加一句 `SELECT 1;`（golang-migrate 不接受空文件时需要）。
理由：已有库里这些行是早先 boot seed 写进去的，down 无法区分“本迁移插入的”和“原来就有的”。如果执行 `DELETE`，会通过 `ON DELETE CASCADE` 连带清空 sys_role_menus 和 sys_menu_apis，并且删掉用户自定义的子菜单挂载关系，后果不可接受。回滚代码时，旧版 Go seed 会用 FirstOrCreate 和已有数据共存，所以 no-op down 是安全的。

### 2.4 Go 侧删除与保留边界

| 位置 | 处理 |
| --- | --- |
| `server/internal/app/seed_data.go` | **整个删除**（`apiSeeds`、`menuSeeds`）。前置检索 `grep -rn "menuSeeds\|apiSeeds\|seedMenusAndAPIs\|apiSeed{\|menuSeed{" server/`，确认除 seed.go 和 seed_data.go 外没有其他引用；如果测试里有引用，一并改（见 2.5） |
| `seed.go:16-35` 类型 `apiSeed` / `menuSeed` | 删除 |
| `seed.go:125-183` `seedMenusAndAPIs` | 替换为 `grantSuperAdminMenus(tx)`：查出 super_admin 角色 id（同 `:141-144`）后，执行一条 SQL：`INSERT INTO sys_role_menus (tenant_id, role_id, menu_id) SELECT ?, ?, m.id FROM sys_menus m WHERE m.tenant_id = ? AND m.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM sys_role_menus rm WHERE rm.tenant_id = ? AND rm.role_id = ? AND rm.menu_id = m.id)`（也可以改用 `ON CONFLICT (tenant_id, role_id, menu_id) DO NOTHING`）。这样每次启动都会把**全量菜单**授权给 super_admin，包括以后新迁移加入的菜单，行为和现状一致 |
| `seed.go:42` 调用点 | 改为 `grantSuperAdminMenus(tx)`，顺序保持在 `seedAdmin` 之后 |
| 保留不动 | `seedAdmin`（默认管理员、super_admin、总部组织、系统管理员职位、用户-角色、用户-职位）、`seedDictionaries`、`seedJobs` |
| `app.go:80` / `:153` | 不改，顺序已经正确 |
| 并发/多实例 | 多实例同时启动时，`INSERT … WHERE NOT EXISTS` 可能撞上 PK 冲突。**必须**用 `ON CONFLICT (tenant_id, role_id, menu_id) DO NOTHING`，比 NOT EXISTS 更稳。迁移本身有 golang-migrate 的 advisory lock 保证串行 |

后续约定（写进 `CLAUDE.md` 或 `docs/` 开发指南，由后端工程师顺手补一句）：**新增受保护路由或菜单时，必须新增 SQL 迁移**（照搬 000015 的自然键写法），不要再改 Go seed。

### 2.5 测试调整面

前置检索：`ls server/internal/app/*_test.go`，以及 `grep -rn "seed\|sys_menus\|menuSeeds" server/internal/app/*_test.go`。

| 测试 | 内容 |
| --- | --- |
| **fresh 流程**（新增或改造现有 internal/app 集成测试，沿用现有的测试库 / testcontainers 方式） | 空库 → `database.Migrate` → `seed()`。断言：sys_apis 行数等于 seed_data.go 删除前的 `len(apiSeeds)`（预期 73）；sys_menus 等于 51；sys_menu_apis 等于 71；sys_role_menus 中 super_admin 的授权数等于 sys_menus 行数；所有 `parent_id` 非空的菜单，其父菜单都存在 |
| **已有库共存** | 空库先 migrate 到 000014（`m.Migrate(14)`），在旧版逻辑下写入一份等价数据（可以从测试 fixture SQL 灌入，因为 seed_data.go 已删），再 migrate 到最新，最后执行 `seed()`。断言：三张表的行数**不变**、id 不变、无报错 |
| **幂等** | `seed()` 连续执行两次，sys_role_menus 行数不变 |
| **软删不复活** | 软删一个菜单后重启（再执行一次 `seed()`），该菜单仍是软删状态（这是行为改进，要在 PR 和 CHANGELOG 里说明） |
| **路由注册校验** | 启动级测试或 smoke：`verifyRouteRegistry` 通过（迁移漏了 API 会直接启动失败，这是最强的兜底断言） |
| **down** | `migrate down 1` 后三张表数据不变，然后 `migrate up` 仍然成功 |

### 2.6 回滚安全性

- 回滚代码但保留迁移：旧版 boot seed 用 FirstOrCreate 按 code / method+path 查到已有行，不会重复插入，可以安全共存。
- 执行 down：no-op，数据不动，可以安全执行。
- 唯一要注意的：如果回滚到旧代码，旧 seed 会复活软删菜单（这是旧行为）。

### 2.7 验收

```bash
cd server && go build ./... && go vet ./internal/app/...
cd server && go test ./internal/app/... -count=1             # 全部通过，含 2.5 新增用例
# fresh 库：
dropdb -p 5439 keel_fresh --if-exists && createdb -p 5439 keel_fresh
KEEL_DATABASE_DSN=postgres://…/keel_fresh  <按 README 启动后端>   # 日志无 "is not registered in sys_apis"
psql -p 5439 keel_fresh -c "select (select count(*) from sys_apis) apis,(select count(*) from sys_menus) menus,(select count(*) from sys_menu_apis) links;"
# 预期 73 | 51 | 71（以 seed_data.go 删除前的统计为准）
# 已有库（dev 5439/keel）：
<启动后端>; psql -p 5439 keel -c "select version, dirty from schema_migrations;"   # 预期 15 | f
psql -p 5439 keel -c "<同上计数>"   # 与迁移前完全一致
```

---

## 问题 3：AI 集成相关的占位链接替换为真实地址

### 3.1 根因结论

- `server/internal/modules/aiintegration/llmstxt.go:20`：repository 常量已经是 `https://github.com/dev-gale/keel`，在线 `/llms.txt` 也正确（brief 已确认），**后端不用改**。
- `docs/prototypes/llms-txt.html`：约 11 处“本站接口”的示例链接仍然用假域名 `https://demo.keel.dev/...`。
- `frontend/src/pages/ai/*` 和 `skills/**/SKILL.md` 可能有同类占位。本次会话没有检索工具，**交给全栈工程师在任务第一步检索确认**（命令见 3.3）。

### 3.2 链接表达规则（团队统一执行）

| 链接类别 | 表达方式 | 例子 |
| --- | --- | --- |
| 指向“本站”接口或页面的示例（部署后的域名因人而异） | **相对路径**；需要绝对 URL 的地方（比如给外部 AI 客户端配置的 MCP 地址）用 `<your-host>` 占位，并在首次出现处加注释或说明 | `/api/v1/users`、`/llms.txt`、`https://<your-host>/mcp`，并注明“`<your-host>` 为你的 Keel 部署域名” |
| 前端运行时需要展示完整地址 | 用 `window.location.origin` 动态拼接，**不要硬编码域名** | `${window.location.origin}/llms.txt` |
| 仓库、源码、Issue、文档链接 | 真实 GitHub：`https://github.com/dev-gale/keel`（子路径用 `/blob/main/...`、`/issues`） | — |
| 第三方官方文档（MCP 规范、llms.txt 规范等） | 保持原真实地址 | — |
| 禁止 | `demo.keel.dev`、`example.com`（RFC 示例域名只允许出现在测试里）、`your-org/keel`、`github.com/xxx` 这类假仓库 | — |

### 3.3 改动点清单

前置检索（全栈工程师第一步，把结果贴进 PR）：
```bash
grep -rnE "demo\.keel\.dev|example\.com|your-org|your-host|github\.com/(?!dev-gale/keel)" \
  docs/prototypes frontend/src/pages/ai skills server/internal/modules/aiintegration README*.md docs/*.md \
  --include=*.{html,md,tsx,ts,go} 
# grep 不支持 (?!) 时改用：grep -rnE "github\.com/" … | grep -v "github.com/dev-gale/keel"
```

| 文件 | 改法 |
| --- | --- |
| `docs/prototypes/llms-txt.html`（约 11 处） | 本站接口一律改成相对路径 `/api/v1/...`、`/llms.txt`；仓库链接改成 `https://github.com/dev-gale/keel` |
| `frontend/src/pages/ai/*`（按检索结果） | 硬编码的本站域名改为 `window.location.origin` 拼接；仓库链接用真实地址。如果多处都要用仓库地址，抽成 `frontend/src/constants/` 下的常量（例如 `REPO_URL`），不要分散硬编码 |
| `skills/**/SKILL.md`（按检索结果） | 本站地址改成 `<your-host>` 加说明；仓库链接改成真实地址 |
| `server/internal/modules/aiintegration/*` | 预期不需要改；只有检索命中时才改，而且要先和后端工程师确认（它属于后端文件，会有 embed 或测试快照） |

### 3.4 验收

```bash
grep -rn "demo.keel.dev" . --exclude-dir=node_modules --exclude-dir=.git            # 预期 0 行
grep -rnE "github\.com/" docs/prototypes frontend/src/pages/ai skills | grep -v "dev-gale/keel" # 预期 0 行（第三方规范链接除外，需在 PR 里逐条说明）
cd frontend && npx tsc --noEmit                                                       # 退出码 0
```
行为验证：浏览器直接打开 `docs/prototypes/llms-txt.html`，链接为相对路径，仓库链接能跳到 GitHub；前端 AI 三页展示的地址等于当前访问域名。

---

## 派单表

> 规则：杂活派全栈工程师，后端难活派后端工程师；同一文件同一时间只有一个人改；按波次推进，上一波验收通过才进下一波。

| ID | 任务 | 负责人 | 波次 | 依赖 | 独占文件 | 验收命令 / 预期 |
| --- | --- | --- | --- | --- | --- | --- |
| **T1** | 编写迁移 000015 up/down（自然键、父先子后、ON CONFLICT 用部分索引、down no-op、末尾自检），从 seed_data.go 逐项翻译 | **后端工程师** | W1 | 无 | `server/migrations/000015_seed_navigation.{up,down}.sql`（只读 seed_data.go） | 对一个空库执行 `cd server && go run ./cmd/migrate up`（以 README 实际命令为准）→ 成功；用 2.7 的 psql 计数得到 73/51/71；再执行一次 up → `no change`；对 dev 库执行 up → 计数不变，`schema_migrations` 为 15/f |
| **T3** | 顶栏二级菜单补图标（方案 a′）及单测；先看 `git show 51721a1` | **全栈工程师** | W1 | 无 | `frontend/src/app.tsx`、`frontend/src/services/menu.tsx`、菜单单测文件 | `cd frontend && npx tsc --noEmit && npx vitest run src/services`（以实际 test 脚本为准）通过；手工验收 1.4 的 4 条行为 |
| **T4** | 占位链接检索与替换（原型、AI 三页、SKILL.md） | **全栈工程师** | W1（与 T3 文件不相交，同一人可串行做，也可以分给两个全栈实例并行） | 无 | `docs/prototypes/llms-txt.html`、`frontend/src/pages/ai/**`、`skills/**`、（如有需要）新常量文件 | 3.4 的三条命令都符合预期 |
| **T2** | 删除 seed_data.go 和 seed 类型；用 `grantSuperAdminMenus`（ON CONFLICT DO NOTHING）替换 `seedMenusAndAPIs`；在开发指南里补一句“新路由要加迁移” | **后端工程师** | W2 | T1 | `server/internal/app/seed.go`、`server/internal/app/seed_data.go`（删除）、开发指南文档一处 | `cd server && go build ./... && go vet ./...` 通过；`grep -rn "menuSeeds\|apiSeeds\|seedMenusAndAPIs" server/` 为 0 行；fresh 库启动日志无 `not registered in sys_apis`，并且 `select count(*) from sys_role_menus rm join sys_roles r on r.id = rm.role_id where r.code = 'super_admin'` 等于 sys_menus 行数 |
| **T5** | internal/app 集成测试：fresh、已有库共存、幂等、软删不复活、down no-op（见 2.5） | **后端工程师** | W3 | T1、T2 | `server/internal/app/*_test.go`（按检索结果，只改与 seed 相关的测试文件）、测试 fixture SQL（新建于 `server/internal/app/testdata/`） | `cd server && go test ./internal/app/... -count=1 -run 'Seed\|Migrat'` 全部通过；`cd server && go test ./... -count=1` 无回归 |
| **T6** | 端到端联调与回归：fresh 库加 dev 库双跑，执行 smoke、api-flow、e2e；必要时更新 e2e 菜单图标断言（1.4 的 DOM 断言） | **全栈工程师** | W4 | T2、T3、T4、T5 | 只改 e2e 断言文件（如需），不改业务代码 | 跑项目现有的 smoke / api-flow / e2e 脚本（以 Makefile、package.json 为准）全部通过；登录后顶栏图标、菜单导航、角色授权页菜单树均正常 |

同文件冲突检查：W1 中 T1（migrations）、T3（app.tsx、menu.tsx）、T4（docs/prototypes、pages/ai、skills）互不相交；`seed.go` 和 `seed_data.go` 只出现在 T2；测试文件只出现在 T5。✅

---

## 实施顺序与文件边界

**顺序**：W1（T1 ∥ T3 ∥ T4）→ W2（T2）→ W3（T5）→ W4（T6）。问题 1 和问题 3 不依赖后端，W1 结束即可单独合并；问题 2 要等 T1+T2+T5 一起合并（同一个 PR），**避免出现“迁移已合并但 Go seed 还在”或“seed 已删但迁移还没合并”的中间状态**。即使出现前一种，FirstOrCreate 也能兼容，但后一种会导致 fresh 库没有导航，必须避免。

**可改**：上表“独占文件”列出的文件。
**禁改**：
- `server/migrations/000001~000014*`（已发布的迁移不可修改）
- `node_modules/**`（除非启用方案 f 并走 patch-package，必须先评审）
- `server/internal/app/app.go`（迁移和 seed 的顺序已经正确）
- `frontend/src/constants/icons.ts`、后端 `/auth/me` 相关代码
- `server/internal/modules/aiintegration/llmstxt.go`（已正确）

**回归风险**：

| 范围 | 可能受影响的断言 | 应对 |
| --- | --- | --- |
| smoke | 启动阶段的 `verifyRouteRegistry`：迁移漏了 API 会直接启动失败 | T1 末尾自检 + T5 fresh 用例 |
| api-flow | 依赖菜单/API 行数、菜单 id 或 super_admin 授权数量的断言；如果断言**写死了 id**，fresh 库 id 顺序可能变化（按层插入，而不是原来的深度优先） | T6 检索 api-flow 中的硬编码 menu id，改成按 code 查询 |
| e2e | 顶栏菜单 DOM 结构（新增图标节点）；按文字定位的选择器不受影响，按 `:nth-child`、`.anticon` 数量定位的可能受影响 | T6 更新选择器 |
| 角色授权页 | 菜单树顺序由 sort 决定，与 id 无关，预期不受影响 | T6 手工点检 |
| 行为变化 | 软删的种子菜单在重启后**不再被复活** | 写入 CHANGELOG / PR 说明 |

---

## 不做清单

- 不修改 pro-components 源码，不打 patch（除非 a′ 实测失败且评审通过）。
- 不改侧栏（side/mix）多级菜单的图标表现，也不给顶栏弹出层里的**三级目录标题**补图标（`subMenuItemRender` 范畴，当前菜单树里没有这种层级，后续有需要再提）。
- 不把 super_admin 授权、默认管理员、组织、职位、字典、任务种子迁到 SQL（它们依赖配置里的管理员密码，或属于引导数据，留在 Go seed）。
- 不给非默认租户（tenant_id ≠ 1）铺导航数据（租户开通流程另议）。
- 不写可执行删除的 down 迁移。
- 不修改已发布的迁移 000001~000014。
- 不改动 `llmstxt.go` 和在线 `/llms.txt` 的内容。
- 不重构 AI 三页的 UI，只替换链接。
- 不处理“软删 API 导致 verifyRouteRegistry 失败”这个既有问题。

---

_计划已定稿（2026-11-30）。检索类事实（问题 3 的前端/skills 占位链接、测试文件清单、迁移最大编号）没有在本会话中验证，由各任务的“前置检索”步骤确认。_

---

## 附录：编排方核验结论（必读，覆盖上文相应条目）

> 计划定稿后，编排方逐条核对了代码。以下 5 条为**实际发现的偏差**，实施时以本附录为准。

### A1（严重，会导致编译失败）`aiintegration.go` 也引用 `apiSeeds`

`server/internal/app/aiintegration.go:25-27`：

```go
routes := make([]aiintegration.RouteGroup, 0, len(apiSeeds))
for _, spec := range apiSeeds {
	routes = append(routes, aiintegration.RouteGroup{Method: spec.Method, Path: spec.Path, Group: spec.GroupName, Label: spec.Name})
}
```

这是 `/llms.txt` 里「核心接口」分组的元数据来源。**T2 删除 `seed_data.go` 前必须先改这里**，否则编译失败。

改法（仍由后端工程师在 T2 内完成）：把 `registerLLMs` 改为从数据库读取启用的 API 清单，签名加 `db *gorm.DB`：

```go
func registerLLMs(router *gin.Engine, db *gorm.DB, skills aiintegration.Skills, logger *slog.Logger) {
	var apis []model.API
	if err := db.Where("status = 'enabled' AND deleted_at IS NULL").Order("group_name, path").Find(&apis).Error; err != nil {
		logger.Warn("load API registry for llms.txt", "error", err)
	}
	routes := make([]aiintegration.RouteGroup, 0, len(apis))
	for _, api := range apis {
		routes = append(routes, aiintegration.RouteGroup{Method: api.Method, Path: api.Path, Group: api.GroupName, Label: api.Name})
	}
	skills.RegisterLLMs(router, routes, logger)
}
```

调用点 `app.go:176` 同步改为 `registerLLMs(router, db, skills, logger)`（`app.go` 仍在“禁改”名单内，**仅允许改这一行调用**）。
`server/internal/app/aiintegration_test.go:32` 同步调整（该测试直接调 `registerLLMs`）。

注意：**必须在迁移 000015 之后**才会读到数据；`registerLLMs` 在 `seed()` 之后执行（`app.go` 顺序已正确），fresh 库也是先 migrate 再 seed 再注册路由，安全。测试里若 db 无 API 行，`/llms.txt` 只是“核心接口”分组为空，不会失败——`TestAIIntegrationPublicLLMs` 只断言 skills 相关行，不受影响。

### A2（严重，会静默插不进数据）RLS 强制行级安全

`000006_tenant_rls.up.sql` 对 `sys_menus` / `sys_apis` / `sys_menu_apis` 执行了 `ENABLE + FORCE ROW LEVEL SECURITY`，策略要求 `tenant_id = current_setting('app.tenant_id')`。

- 迁移使用的是 `cfg.Database.DSN`（属主账号，通常是 superuser）。**superuser 默认不受 RLS 约束**，所以 fresh 库（`postgres` 库主）能插入——但一旦生产用非 superuser 属主跑迁移就会静默丢行（`INSERT ... SELECT` 的 `NOT EXISTS` 全为真、插入被策略拦掉 → 实际 0 行）。
- 因此 **000015 的 up/down 必须在文件开头显式**：

```sql
SET LOCAL row_security = off;
```

与 `000014_unified_sys_logs.up.sql:3` 的做法保持一致（同一仓库既有先例，照抄即可）。`SET LOCAL` 在 golang-migrate 的单事务里会作用于整个文件。

另外 `INSERT ... SELECT ... WHERE NOT EXISTS` 在 `row_security = off` + 非 superuser 属主下依然受策略约束（关不掉 FORCE），所以更稳妥：**在 up 文件里再加 `SELECT set_config('app.tenant_id', '1', true);`**（`true` = 事务级，等价 `SET LOCAL`）。两条都加，双保险，且对 superuser 无副作用。

`grantSuperAdminMenus`（T2）走的是应用连接（`keel_runtime`，非 superuser、非 BYPASSRLS），GORM 连接已由租户中间件设置 `app.tenant_id`；seed 在启动时无请求上下文，需要确认 `seed()` 用的 tx 是否已设置 `app.tenant_id`——**T2 的前置核对项**：`grep -n "app.tenant_id\|set_config" server/internal/platform/database/*.go server/internal/app/*.go`；若未设置，在 `grantSuperAdminMenus` 的 tx 开头执行 `tx.Exec("SELECT set_config('app.tenant_id', '1', true)")`。

> 现状能跑通（seed 原逻辑同样插 `sys_menus`）说明现有连接一定已设置或用了属主连接——照抄现状即可，不要引入新假设。

### A3（重要，计划外的必要改动）`postinstall`/测试脚本不存在

计划 T3 的验收写了 `npx vitest run src/services`，但 `frontend/package.json` **没有 vitest/jest 依赖，也没有 test 脚本**（scripts 只有 dev/build/typecheck/lint/e2e/e2e:api）。因此：

- **不新增单测框架**。T3 的自动化验收改为：`npm run typecheck`、`npm run lint`、`npm run build` 三绿 + Playwright 断言（下方 A4）。
- 若确实想加单测，需单独评审（新增依赖属于计划外，本次不做）。

### A4（补充）图标效果的可执行验收

`frontend/tests/e2e/smoke.cjs` 已有 Playwright + 登录流程，可在其中（或临时脚本）追加：

```js
await page.locator('.ant-menu-submenu-title', { hasText: '系统管理' }).hover();
await page.waitForTimeout(500); // 等浮层动画
const icons = page.locator('.ant-menu-submenu-popup .ant-pro-base-menu-horizontal-item-icon .anticon svg');
expect(await icons.count()).toBeGreaterThanOrEqual(7);
```

用 `npm run e2e` 实跑（需要 `E2E_PASSWORD` 环境变量）。**这是问题 1 的唯一可信验收**——TypeScript 通过不代表图标渲染出来。

### A5（勘误）`app.tsx` 的 `menuDataRender` 已在 `:69`

计划 1.3 说“在 layout 闭包里先算出 menuData”，实际 `app.tsx:69` 已是 `menuDataRender: () => buildMenuRoutes(...)`。T3 只需：

- 把 `buildMenuRoutes` 的结果提升为闭包内局部变量 `const menuData = buildMenuRoutes(initialState?.profile?.menus ?? [])`，`menuDataRender: () => menuData`；
- 计算 `const topLevelPaths = new Set(menuData.map((m) => m.path).filter(Boolean))`；
- `menuItemRender` 增加第三参 `menuProps` 并调用新增的 `renderMenuItemContent`。

`frontend` 未安装 `clsx`（`package.json` 无该依赖，尽管 pro-components 内部用了），因此 **`renderMenuItemContent` 里拼接 className 用模板字符串，不要 import clsx**：

```tsx
const bc = menuProps?.baseClassName ?? 'ant-pro-base-menu';
const hashId = menuProps?.hashId ?? '';
const cls = (...parts: Array<string | false | undefined>) => parts.filter(Boolean).join(' ');
```

---

**结论：计划整体可执行；A1/A2 为必改项，A3/A5 为避免执行者踩空。以下派单表覆盖上述修正后的范围。**

---

## 实施记录（2026-12-01）

| 任务 | 负责人 | 结果 |
| --- | --- | --- |
| T1 迁移 000015 | 后端工程师 | 完成。fresh/已有库/dev 三路径验证：73/51/71、0 孤儿、幂等、down no-op |
| T2 Go 种子瘦身 | 后端工程师 | 完成。`seed_data.go` 删除；`grantSuperAdminMenus` 幂等授权；`registerLLMs` 改读 sys_apis |
| T3 顶栏二级图标 | 全栈工程师 | 完成。`renderMenuItemContent` + `menuDataRender` 复用；Playwright 实测 7/7、10/10、3/3 |
| T4 占位链接 | 全栈工程师 | 完成。`llms-txt.html` 11 处 + `mcp.html` 4 处 localhost；全仓 0 假域名 |
| 追加：AI 三菜单 icon 回填 | 编排方 | 000015 增加 `UPDATE ... WHERE icon 为空`，不覆盖手工配置 |
| T5 集成测试 | 后端工程师 | 进行中 |
| T6 端到端回归 | 全栈工程师 | 进行中 |
