import { Modal } from 'antd';
import type { ColProps } from 'antd';
import { ProForm } from '@ant-design/pro-components';
import type { ProFormInstance } from '@ant-design/pro-components';
import { useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { MODAL_MAX_WIDTH, MODAL_TOP, modalWidthFor } from '@/constants/modalWidth';
import { formLabelWidth } from '@/utils/formLabelWidth';

/** 标签列配置：直接传 antd ColProps，或传标签文案数组由 formLabelWidth 自动计算 */
type LabelColInput = ColProps | string[];

interface EntityModalFormProps<T> {
  open: boolean;
  title: ReactNode;
  /** 弹窗宽度，默认 520；字段多时按 modalWidthFor 传值 */
  width?: number;
  labelCol?: LabelColInput;
  /** 编辑场景的表单初始值 */
  initialValues?: object;
  /** 提交回调；异常请在内部 catch 并提示，组件仅负责 loading */
  // biome-ignore lint/suspicious/noConfusingVoidType: 兼容页面 async 处理器的 Promise<void> 返回
  onFinish: (values: T) => Promise<void | boolean>;
  onCancel: () => void;
  /** 覆盖内部自动管理的提交 loading */
  confirmLoading?: boolean;
  children?: ReactNode;
}

function resolveLabelCol(labelCol?: LabelColInput): ColProps | undefined {
  if (!labelCol) return { flex: formLabelWidth([]) };
  if (Array.isArray(labelCol)) return { flex: formLabelWidth(labelCol) };
  return labelCol;
}

/**
 * 统一弹窗表单外壳（F-35）：antd Modal + pro-components ProForm。
 * 布局对齐 user 页现有规范：水平布局、标签右对齐、弹窗 top=72、body maxWidth 限宽，
 * 并挂 `app-form-modal` 类名（F-42 收窄 `.ant-modal-body` 样式作用域用）。
 * 关闭后销毁内容（destroyOnHidden），initialValues 在每次打开时重新生效。
 */
export default function EntityModalForm<T extends Record<string, any>>({
  open,
  title,
  width,
  labelCol,
  initialValues,
  onFinish,
  onCancel,
  confirmLoading,
  children,
}: EntityModalFormProps<T>) {
  const formRef = useRef<ProFormInstance<T> | undefined>(undefined);
  const [submitting, setSubmitting] = useState(false);

  const handleFinish = async (values: T) => {
    setSubmitting(true);
    try {
      await onFinish(values);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      open={open}
      title={title}
      width={width ?? modalWidthFor(0)}
      confirmLoading={confirmLoading ?? submitting}
      onCancel={onCancel}
      onOk={() => formRef.current?.submit()}
      okText="保存"
      cancelText="取消"
      destroyOnHidden
      className="app-form-modal"
      style={{ top: MODAL_TOP }}
      styles={{ body: { maxWidth: MODAL_MAX_WIDTH } }}
    >
      <ProForm<T>
        formRef={formRef}
        onFinish={handleFinish}
        submitter={false}
        layout="horizontal"
        labelAlign="right"
        labelCol={resolveLabelCol(labelCol)}
        wrapperCol={{ flex: 'auto' }}
        initialValues={initialValues}
      >
        {children}
      </ProForm>
    </Modal>
  );
}
