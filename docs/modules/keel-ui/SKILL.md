---
name: keel-ui
description: 抽取或修改公共表格、弹窗表单、启停开关、删除确认及查询和布局工具时使用。
---
# 维护公共组件与工具

让公共组件处理交互，让业务页面决定权限、请求和刷新时机。改动公共属性前先查全部调用点。

## 选择组件
- `frontend/src/components/TablePage.tsx` 的 `TablePage` 接收 `table` 和 `children`，使用 `useTableScroll` 计算高度。传入 `onRequestError` 会替换默认提示；`401` 刷新交给 `frontend/src/services/request.ts`。
- `frontend/src/components/EntityModalForm/index.tsx` 的 `EntityModalForm` 管理提交等待，页面在 `onFinish` 内捕获错误。关闭销毁后下次打开重新应用 `initialValues`。
- `frontend/src/components/StatusSwitch/index.tsx` 的 `StatusSwitch` 接受 `enabled` 或 `disabled`；`onToggle` 接收目标状态，失败须抛错，由组件提示，避免二次弹错。
- `frontend/src/components/DeleteConfirm/index.tsx` 的 `DeleteConfirm` 将删除交给 `onConfirm`，不要在渲染阶段执行写请求。

## 变更步骤
1. 在调用页用 `frontend/src/services/access.ts` 的 `hasPermission` 判断操作权限。`disabledReason` 仅解释禁用原因，不能替代接口鉴权。
2. 使用 `frontend/src/utils/query.ts` 的 `buildPageQuery` 明列请求键，先映射分页字段。转换后跳过空串、`null` 和 `undefined`，保留 `0` 和 `false`。
3. 列宽用 `frontend/src/utils/actionColumnWidth.ts` 的 `actionColumnWidth`，表单可传标签数组给 `labelCol`，由 `formLabelWidth` 计算。
4. 写入成功后更新受控状态或重载列表。涉及确认弹窗时检查取消不写入、确认只请求一次。

## 最小验证
执行 `npm --prefix frontend run typecheck`，再核对新建切换编辑时不残留旧值、请求失败后开关显示原状态。

关联技能：[keel-dashboard](../keel-dashboard/SKILL.md)、[keel-account](../keel-account/SKILL.md)、[keel-navigation](../keel-navigation/SKILL.md)。
