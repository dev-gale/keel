import { PlusOutlined, ReloadOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { App, Button, Popconfirm, Tag, Upload } from 'antd';
import { useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import DeleteConfirm from '@/components/DeleteConfirm';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { buildPageQuery } from '@/utils/query';
import { errorMessage } from '@/utils/error';
import { FILE_SCAN_STATUS_ENUM } from '@/constants/status';
import { formatBytes } from '@/utils/format';
import { apiRequest, BASE, type PageData } from '@/services/request';
import type { FileRecord } from '@/services/types';

const scanColor: Record<string, string> = {
  pending_scan: 'default',
  scanning: 'processing',
  clean: 'success',
  infected: 'error',
  failed: 'warning',
};

const SOURCE_ENUM = {
  user_upload: { text: '用户上传' },
  system_generated: { text: '系统生成' },
  import: { text: '导入' },
  job_output: { text: '任务输出' },
} as const;

const columns: ProColumns<FileRecord>[] = [
  { title: '文件名', dataIndex: 'original_name', ellipsis: true },
  { title: '类型', dataIndex: 'file_type', width: 100, search: false },
  { title: '来源', dataIndex: 'source', width: 130, valueEnum: SOURCE_ENUM },
  { title: '存储', dataIndex: 'provider', width: 100, search: false },
  {
    title: '大小',
    dataIndex: 'size_bytes',
    width: 110,
    search: false,
    render: (_, record) => formatBytes(record.size_bytes),
  },
  {
    title: '扫描状态',
    dataIndex: 'scan_status',
    width: 130,
    valueEnum: FILE_SCAN_STATUS_ENUM,
    render: (_, record) => (
      <Tag color={scanColor[record.scan_status]}>{FILE_SCAN_STATUS_ENUM[record.scan_status]?.text ?? record.scan_status}</Tag>
    ),
  },
  { title: '上传时间', dataIndex: 'created_at', valueType: 'dateTime', width: 180, search: false },
];

export default function FilePage() {
  const { message } = App.useApp();
  const actionRef = useRef<ActionType>(null);
  const [downloadingId, setDownloadingId] = useState<number | null>(null);

  const handleDownload = async (record: FileRecord) => {
    if (downloadingId !== null) return;
    setDownloadingId(record.id);
    try {
      const { ticket } = await apiRequest<{ ticket: string }>(`/files/${record.id}/download-ticket`, { method: 'POST' });
      window.open(`${BASE}/files/${record.id}/download?ticket=${encodeURIComponent(ticket)}`);
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      setDownloadingId(null);
    }
  };

  return (
    <TablePage<FileRecord>
      table={{
        actionRef,
        toolBarRender: () => [
          <Upload
            key="upload"
            showUploadList={false}
            customRequest={async ({ file, onSuccess, onError }) => {
              const formData = new FormData();
              formData.append('file', file as File);
              formData.append('source', 'user_upload');
              try {
                await apiRequest('/files', { method: 'POST', formData });
                message.success('上传成功');
                actionRef.current?.reload();
                onSuccess?.(undefined);
              } catch (error) {
                message.error(errorMessage(error));
                onError?.(error as Error);
              }
            }}
          >
            <Button type="primary" icon={<PlusOutlined />}>上传文件</Button>
          </Upload>,
          <Popconfirm
            key="rescan"
            title="重扫全部文件？"
            description="将重新排队所有文件的安全扫描，文件多时耗时较长"
            okText="重扫"
            cancelText="取消"
            onConfirm={async () => {
              try {
                const result = await apiRequest<{ queued: number }>('/files/rescan-all', { method: 'POST' });
                message.success(`已重新排队 ${result.queued} 个文件`);
                actionRef.current?.reload();
              } catch (error) {
                message.error(errorMessage(error));
              }
            }}
          >
            <Button icon={<ReloadOutlined />}>全部复检</Button>
          </Popconfirm>,
        ],
        columns: [
          ...columns,
          {
            title: '操作',
            valueType: 'option',
            width: actionColumnWidth(['下载', '复检', '删除']),
            render: (_, record) => [
              record.scan_status === 'clean' ? (
                <Button
                  key="download"
                  type="link"
                  size="small"
                  loading={downloadingId === record.id}
                  onClick={() => handleDownload(record)}
                >
                  下载
                </Button>
              ) : (
                <span key="download" style={{ color: 'rgba(0,0,0,0.25)' }}>不可下载</span>
              ),
              <Button
                key="rescan"
                type="link"
                size="small"
                onClick={async () => {
                  try {
                    await apiRequest(`/files/${record.id}/rescan`, { method: 'POST' });
                    message.success('已重新排队扫描');
                    actionRef.current?.reload();
                  } catch (error) {
                    message.error(errorMessage(error));
                  }
                }}
              >
                复检
              </Button>,
              <DeleteConfirm
                key="delete"
                title="删除该文件？"
                onConfirm={async () => {
                  try {
                    await apiRequest(`/files/${record.id}`, { method: 'DELETE' });
                    message.success(`已删除文件「${record.original_name}」`);
                    actionRef.current?.reload();
                  } catch (error) {
                    message.error(errorMessage(error));
                  }
                }}
              >
                <Button type="link" size="small" danger>删除</Button>
              </DeleteConfirm>,
            ],
          },
        ],
        request: async (params) => {
          const query = buildPageQuery(
            { ...params, page: params.current, page_size: params.pageSize, keyword: params.original_name },
            ['page', 'page_size', 'keyword', 'file_type', 'source', 'scan_status'],
            {
              page: (value) => Number(value ?? 1),
              page_size: (value) => Number(value ?? 20),
              keyword: (value) => (typeof value === 'string' ? value.trim() : ''),
            },
          );
          const data = await apiRequest<PageData<FileRecord>>(`/files?${query}`);
          return { data: data.items, total: data.total, success: true };
        },
        pagination: { defaultPageSize: 20 },
      }}
    />
  );
}
