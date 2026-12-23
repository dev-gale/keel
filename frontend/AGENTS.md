# Keel 前端设计规范

先看[任务索引](../AGENTS.md)，按需选业务技能。路径相对 frontend/。使用项目已锁定的 Umi Max、React、TypeScript strict、antd v6 和 ProComponents；不要引入第二套 UI、请求层或全局状态方案。

## 新增或调整页面

1. 在 `config/routes.<域>.ts` 用 `protectedRoute(path, name, component)` 注册业务页面，保持 `config/routes.ts` 的登录、工作台、业务、兜底顺序。路由只匹配和守卫，导航来自 Profile.menus；菜单路径、页面权限、接口权限分别验证。看[导航](../docs/modules/keel-navigation/SKILL.md)。
2. `src/services/<域>/<模块>.ts` 封装请求与输入、响应类型；公共类型在 `src/services/types.ts`。坚持 `apiRequest<T>`、相对 API 路径、`URLSearchParams` 和 snake_case 契约。不要在页面拼接 Bearer、另做刷新、保存 Token 到浏览器存储或绕过[统一传输](../docs/modules/keel-payload/SKILL.md)。上传用 formData，下载遵守票据契约。
3. `src/pages/<域>/<模块>/index.tsx` 只管理交互与展示。请求失败用 `errorMessage` 和 `App.useApp()`；区分加载、无数据、无匹配、无权与失败。依赖变化后拒绝过期结果覆盖新选择。敏感操作不能只依赖前端隐藏按钮。
4. 普通 CRUD 参考 `src/pages/system/user/index.tsx`；主从布局参考[字典](../docs/modules/keel-dictionary/SKILL.md)；导航树参考[菜单](../docs/modules/keel-menu/SKILL.md)。业务枚举沿用接口值，展示统一中文映射，状态与删除语义分离。

## 交互与复用

- 先看[公共组件](../docs/modules/keel-ui/SKILL.md)：TablePage、EntityModalForm、StatusSwitch、DeleteConfirm、PromptModal 等。危险操作优先气泡二次确认，说明对象及后果。不要为普通实体新建独立向导。弹窗宽度、标签对齐、操作列宽分别复用 `modalWidthFor`、`formLabelWidth`、`actionColumnWidth`，按实际按钮数计算。
- 筛选放 ProTable 搜索区。用 `src/utils/query.ts` 的 buildPageQuery 等按接口白名单转换 current/pageSize → page/page_size，去除空值但保留有效 false/0。日期区间核对时区、端点和后端格式；不对一页数据伪造全量筛选。写入成功刷新对应列表；失败保留表单内容。
- 保持列表紧凑，长编码不折行，省略时可查看原值。复用主题 token。新列表使用 Listy 的 items、rowKey、itemRender；加载和空态单独处理。主从用 Splitter，拖动后验证操作列、滚动和空态。树查找及祖先收集复用 `src/utils/tree.ts`。
- 同级元素 key 必须唯一且稳定。列表用实体 ID；同级新建/编辑表单的 key 必须含实体类型，例如 `type-create` 与 `item-create`。行内按钮不能误触发整行选择。保留键盘操作和可访问名称。

## 验收

从 frontend/ 运行 `npm run typecheck`、`npm run lint`、`npm test`。本地开发用 `npm run dev`，环境变量通过 cross-env 设置，避免依赖 Bash。首次安装使用 `npm ci`。不要手改生成文件或在同一目录并发启动两个 Umi dev 实例；先复用已启动的 `npm run dev`。禁止在服务活跃时清理 `src/.umi`。

浏览器验证普通角色、无权直达、表单校验、加载失败、边界数据及控制台。说明模拟与真实接口各自覆盖范围。`npm run e2e`、`npm run e2e:api` 仅用于已配置凭据的隔离环境；检查端口与代理目标，不提取其他进程凭据。