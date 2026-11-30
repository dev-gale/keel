import { Popconfirm } from 'antd';
import type { PopconfirmProps } from 'antd';
import type { ReactNode } from 'react';

type DeleteConfirmProps = PopconfirmProps & {
  /** 确认标题，沿用页面现有文案风格，如「删除该角色？」 */
  title: ReactNode;
  /** 补充说明（如「删除后不可恢复」） */
  description?: PopconfirmProps['description'];
  /** 确认回调，取消时不触发 */
  onConfirm: PopconfirmProps['onConfirm'];
  /** 确认按钮文案，默认「删除」 */
  okText?: string;
  /** 取消按钮文案，默认「取消」 */
  cancelText?: string;
  children?: ReactNode;
};

/**
 * 危险操作（删除等）的统一二次确认（F-54/F-55）。
 * 基于 antd Popconfirm 封装：确认按钮默认 danger、文案「删除/取消」，
 * 与 role/menu 等页面现有 Popconfirm 用法保持一致。
 */
export default function DeleteConfirm({
  title,
  description,
  onConfirm,
  okText = '删除',
  cancelText = '取消',
  okButtonProps,
  children,
  ...rest
}: DeleteConfirmProps) {
  return (
    <Popconfirm
      {...rest}
      title={title}
      description={description}
      okText={okText}
      cancelText={cancelText}
      okButtonProps={{ danger: true, ...okButtonProps }}
      onConfirm={onConfirm}
    >
      {children}
    </Popconfirm>
  );
}
