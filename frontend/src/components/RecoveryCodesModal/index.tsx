import { CopyOutlined, DownloadOutlined } from '@ant-design/icons';
import { App, Button, Modal, Space, Typography } from 'antd';
import { useState } from 'react';

export default function RecoveryCodesModal({
  codes,
  open,
  onClose,
}: {
  codes: string[];
  open: boolean;
  onClose: () => void;
}) {
  const { message, modal } = App.useApp();
  const [copied, setCopied] = useState(false);

  const requestClose = () => {
    modal.confirm({
      title: '确认已保存恢复码？',
      content: '关闭后将无法再次查看这些恢复码',
      okText: '已保存，关闭',
      cancelText: '返回查看',
      onOk: onClose,
    });
  };

  const copyAll = async () => {
    try {
      await navigator.clipboard.writeText(codes.join('\n'));
      setCopied(true);
      message.success('已复制全部恢复码');
    } catch {
      message.error('复制失败，请手动复制');
    }
  };

  const downloadTxt = () => {
    const blob = new Blob([codes.join('\n')], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = 'recovery-codes.txt';
    link.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Modal
      open={open}
      title="恢复码"
      onCancel={requestClose}
      maskClosable={false}
      keyboard={false}
      className="app-form-modal"
      footer={[
        <Button key="copy" icon={<CopyOutlined />} disabled={!codes.length} onClick={copyAll}>
          {copied ? '已复制' : '一键复制'}
        </Button>,
        <Button key="download" icon={<DownloadOutlined />} disabled={!codes.length} onClick={downloadTxt}>
          下载 .txt
        </Button>,
        <Button key="close" type="primary" onClick={requestClose}>
          确认已保存
        </Button>,
      ]}
    >
      <Typography.Paragraph>请妥善保存以下恢复码，每个恢复码只能使用一次：</Typography.Paragraph>
      <Space wrap size={[8, 8]} style={{ marginBottom: 8 }}>
        {codes.map((code) => (
          <Typography.Text key={code} code copyable={{ text: code }}>
            {code}
          </Typography.Text>
        ))}
      </Space>
    </Modal>
  );
}
