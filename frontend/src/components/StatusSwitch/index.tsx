import { App, Popconfirm, Switch, Tooltip } from 'antd';
import { useState } from 'react';
import type { EntityStatus } from '@/constants/status';

interface StatusSwitchProps {
  /** 当前后端状态枚举（enabled/disabled） */
  status: EntityStatus;
  /** 记录本体，预留参数：供上层通过 render 场景透传，当前逻辑不直接消费 */
  record: unknown;
  /** 切换回调，接收目标状态；失败时抛错由组件提示并回滚显示 */
  onToggle: (status: EntityStatus) => Promise<void>;
  /** 提供后开关禁用，并以 Tooltip 展示不可操作原因 */
  disabledReason?: string;
  /** 提供后切换前弹 Popconfirm 二次确认 */
  confirm?: string;
}

/**
 * 列表内联状态启停开关（F-56）。
 * antd v6 受控 Switch：乐观切换，`onToggle` 失败时因受控属性未变自动回滚显示；
 * loading、成功/失败提示由组件统一处理，`onToggle` 内不要再 toast。
 */
export default function StatusSwitch({
  status,
  onToggle,
  disabledReason,
  confirm,
}: StatusSwitchProps) {
  const { message } = App.useApp();
  const [pending, setPending] = useState(false);
  const checked = status === 'enabled';

  const toggle = async () => {
    const next: EntityStatus = checked ? 'disabled' : 'enabled';
    setPending(true);
    try {
      await onToggle(next);
      message.success(next === 'enabled' ? '已启用' : '已停用');
    } catch (error) {
      // 失败时 status 未更新，受控开关自动回滚，这里只提示错误
      message.error((error as Error).message);
    } finally {
      setPending(false);
    }
  };

  let node = (
    <Switch
      checked={checked}
      checkedChildren="启用"
      unCheckedChildren="停用"
      loading={pending}
      disabled={Boolean(disabledReason)}
      onChange={() => void toggle()}
    />
  );

  if (confirm && !disabledReason) {
    node = (
      <Popconfirm title={confirm} okText="确认" cancelText="取消" onConfirm={() => void toggle()}>
        {node}
      </Popconfirm>
    );
  }

  if (disabledReason) {
    // antd 禁用态组件不触发事件，Tooltip 需要包裹一层 span
    node = (
      <Tooltip title={disabledReason}>
        <span>{node}</span>
      </Tooltip>
    );
  }

  return node;
}
