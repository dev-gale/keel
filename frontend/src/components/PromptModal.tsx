import { Input, Modal } from 'antd';
import { useEffect, useState } from 'react';

interface PromptModalProps {
  open: boolean;
  title: string;
  placeholder?: string;
  /** 文本或密码输入，默认 text */
  inputType?: 'text' | 'password' | 'number';
  initialValue?: string;
  okText?: string;
  cancelText?: string;
  /** 提交回调；返回 false 表示校验失败并保持弹窗打开 */
  onSubmit: (value: string) => Promise<boolean | undefined> | boolean | undefined;
  onCancel: () => void;
}

/**
 * 替代 window.prompt 的受控弹窗：统一为本项目的 antd 视觉，
 * 支持密码输入、必填校验与异步提交。
 */
export function PromptModal({
  open,
  title,
  placeholder,
  inputType = 'text',
  initialValue = '',
  okText = '确定',
  cancelText = '取消',
  onSubmit,
  onCancel,
}: PromptModalProps) {
  const [value, setValue] = useState(initialValue);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (open) {
      setValue(initialValue);
      setError('');
    }
  }, [open, initialValue]);

  const handleOk = async () => {
    if (submitting) return;
    const trimmed = value.trim();
    if (!trimmed) {
      setError('请输入内容');
      return;
    }
    setSubmitting(true);
    try {
      const handled = await onSubmit(trimmed);
      if (handled === false) {
        return;
      }
      onCancel();
    } catch {
      /* 提交失败保持弹窗打开 */
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      open={open}
      title={title}
      onOk={handleOk}
      onCancel={onCancel}
      okText={okText}
      cancelText={cancelText}
      confirmLoading={submitting}
      destroyOnHidden
      maskClosable={false}
      className="app-form-modal"
    >
      <Input
        autoFocus
        value={value}
        disabled={submitting}
        status={error ? 'error' : undefined}
        placeholder={placeholder}
        type={inputType}
        onChange={(event) => {
          setValue(event.target.value);
          if (error) setError('');
        }}
        onPressEnter={handleOk}
      />
      {error ? <div style={{ marginTop: 8, color: 'var(--ant-color-error)', fontSize: 12 }}>{error}</div> : null}
    </Modal>
  );
}
