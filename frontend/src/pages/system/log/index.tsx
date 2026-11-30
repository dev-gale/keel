import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { Button, Descriptions, Drawer, Segmented, Tag } from 'antd';
import { useRef, useState } from 'react';
import dayjs from 'dayjs';
import { TablePage } from '@/components/TablePage';
import { apiRequest, type PageData } from '@/services/request';
import type { SysLog } from '@/services/types';
import { buildPageQuery } from '@/utils/query';

type SysLogType = SysLog['type'];
type TypeFilter = '' | SysLogType;

const typeOptions: { label: string; value: TypeFilter }[] = [
  { label: '全部', value: '' },
  { label: '操作', value: 'operation' },
  { label: '登录', value: 'login' },
  { label: '请求', value: 'request' },
];

const typeEnum: Record<SysLogType, { text: string; color: string }> = {
  operation: { text: '操作', color: 'blue' },
  login: { text: '登录', color: 'purple' },
  request: { text: '请求', color: 'cyan' },
};

const resultEnum: Record<string, { text: string; color?: string }> = {
  attempted: { text: '尝试' },
  denied: { text: '拒绝', color: 'orange' },
  succeeded: { text: '成功', color: 'green' },
  failed: { text: '失败', color: 'red' },
};

const statusColor = (status: number) => (status >= 500 ? 'red' : status >= 400 ? 'orange' : 'green');

const formatTime = (value: string) => dayjs(value).format('YYYY-MM-DD HH:mm:ss');

const formatDetail = (raw: string) => {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
};

const dateRangeColumn: ProColumns<SysLog> = {
  title: '时间范围',
  dataIndex: 'date_range',
  valueType: 'dateRange',
  hideInTable: true,
  search: {
    transform: (value: [string, string]) => ({
      start_at: dayjs(value[0]).startOf('day').toISOString(),
      end_at: dayjs(value[1]).endOf('day').toISOString(),
    }),
  },
};

const columns = (setDetail: (record: SysLog) => void): ProColumns<SysLog>[] => [
  {
    title: '时间',
    dataIndex: 'created_at',
    width: 180,
    search: false,
    render: (_, record) => formatTime(record.created_at),
  },
  {
    title: '类型',
    dataIndex: 'type',
    width: 90,
    search: false,
    render: (_, record) => <Tag color={typeEnum[record.type].color}>{typeEnum[record.type].text}</Tag>,
  },
  { title: '操作人', dataIndex: 'username', width: 140 },
  {
    title: '模块',
    dataIndex: 'module',
    width: 140,
    render: (_, record) => (record.type === 'operation' ? record.module : '-'),
  },
  {
    title: '动作',
    dataIndex: 'action',
    width: 140,
    render: (_, record) => (record.type === 'operation' ? record.action : '-'),
  },
  {
    title: '目标',
    dataIndex: 'target_type',
    width: 160,
    search: false,
    ellipsis: true,
    render: (_, record) => (record.type === 'operation' ? `${record.target_type} #${record.target_id}` : '-'),
  },
  {
    title: '方法',
    dataIndex: 'method',
    width: 90,
    render: (_, record) => (record.type === 'request' ? record.method : '-'),
  },
  {
    title: '路由',
    dataIndex: 'route_path',
    width: 220,
    ellipsis: true,
    render: (_, record) => (record.type === 'request' ? record.route_path : '-'),
  },
  {
    title: '耗时(ms)',
    dataIndex: 'latency_ms',
    width: 110,
    search: false,
    render: (_, record) => (record.type === 'request' ? record.latency_ms : '-'),
  },
  {
    title: '成功',
    dataIndex: 'success',
    width: 90,
    search: false,
    render: (_, record) =>
      record.type === 'login' && record.success !== null ? (
        <Tag color={record.success ? 'green' : 'red'}>{record.success ? '成功' : '失败'}</Tag>
      ) : (
        '-'
      ),
  },
  {
    title: '原因',
    dataIndex: 'reason_code',
    width: 160,
    search: false,
    ellipsis: true,
    render: (_, record) => (record.type === 'login' ? record.reason_code : '-'),
  },
  { title: '请求 ID', dataIndex: 'request_id', width: 260, copyable: true },
  {
    title: '状态码',
    dataIndex: 'status_code',
    width: 100,
    search: false,
    render: (_, record) => {
      const code = record.status_code ?? record.status;
      return code ? <Tag color={statusColor(code)}>{code}</Tag> : '-';
    },
  },
  { title: 'IP', dataIndex: 'ip', width: 140, search: false },
  {
    title: '结果',
    dataIndex: 'result',
    width: 90,
    valueEnum: {
      attempted: { text: '尝试' },
      denied: { text: '拒绝' },
      succeeded: { text: '成功' },
      failed: { text: '失败' },
    },
    render: (_, record) =>
      record.result && resultEnum[record.result] ? (
        <Tag color={resultEnum[record.result].color}>{resultEnum[record.result].text}</Tag>
      ) : null,
  },
  dateRangeColumn,
  {
    title: '详情',
    valueType: 'option',
    width: 80,
    fixed: 'right',
    render: (_, record) => [
      <Button key="detail" type="link" size="small" onClick={() => setDetail(record)}>
        详情
      </Button>,
    ],
  },
];

export default function LogPage() {
  const [detail, setDetail] = useState<SysLog | null>(null);
  const [type, setType] = useState<TypeFilter>('');
  const typeRef = useRef<TypeFilter>('');
  const actionRef = useRef<ActionType | null>(null);

  const handleTypeChange = (value: TypeFilter) => {
    typeRef.current = value;
    setType(value);
    actionRef.current?.reload();
  };

  return (
    <TablePage<SysLog>
      table={{
        headerTitle: (
          <Segmented
            options={typeOptions}
            value={type}
            onChange={(value) => handleTypeChange(value as TypeFilter)}
          />
        ),
        actionRef,
        columns: columns(setDetail),
        request: async (params) => {
          const query = buildPageQuery(params, [
            'username',
            'module',
            'action',
            'request_id',
            'method',
            'route_path',
            'result',
            'start_at',
            'end_at',
          ]);
          if (typeRef.current) {
            query.set('type', typeRef.current);
          }
          query.set('page', String(params.current ?? 1));
          query.set('page_size', String(params.pageSize ?? 20));
          const data = await apiRequest<PageData<SysLog>>(`/logs?${query}`);
          return { data: data.items, total: data.total, success: true };
        },
        pagination: { defaultPageSize: 20 },
      }}
    >
      <Drawer width={560} open={detail !== null} onClose={() => setDetail(null)} title="日志详情">
        {detail && (
          <>
            <Descriptions
              column={1}
              size="small"
              bordered
              items={[
                { key: 'type', label: '类型', children: typeEnum[detail.type].text },
                { key: 'username', label: '操作人', children: detail.username },
                ...(detail.type === 'operation'
                  ? [
                      { key: 'module', label: '模块', children: detail.module },
                      { key: 'action', label: '动作', children: detail.action },
                      { key: 'target', label: '目标', children: `${detail.target_type} #${detail.target_id}` },
                    ]
                  : []),
                ...(detail.type === 'request'
                  ? [
                      { key: 'method', label: '方法', children: detail.method },
                      { key: 'route', label: '路由', children: detail.route_path },
                      { key: 'latency', label: '耗时(ms)', children: detail.latency_ms },
                    ]
                  : []),
                ...(detail.type === 'login'
                  ? [
                      {
                        key: 'success',
                        label: '成功',
                        children: detail.success === null ? '-' : detail.success ? '成功' : '失败',
                      },
                      { key: 'reason', label: '原因', children: detail.reason_code },
                      { key: 'user_agent', label: 'User-Agent', children: detail.user_agent },
                      { key: 'session_id', label: '会话 ID', children: detail.session_id ?? '-' },
                    ]
                  : []),
                ...(detail.result
                  ? [
                      {
                        key: 'result',
                        label: '结果',
                        children: resultEnum[detail.result]?.text ?? detail.result,
                      },
                    ]
                  : []),
                ...(detail.status_code
                  ? [{ key: 'status_code', label: '状态码', children: detail.status_code }]
                  : []),
                { key: 'request_id', label: '请求 ID', children: detail.request_id },
                { key: 'created_at', label: '时间', children: formatTime(detail.created_at) },
              ]}
            />
            {detail.type === 'operation' && (
              <pre
                style={{
                  marginTop: 16,
                  marginBottom: 0,
                  padding: 12,
                  background: '#f5f5f5',
                  borderRadius: 6,
                  whiteSpace: 'pre-wrap',
                  wordBreak: 'break-all',
                  maxHeight: 420,
                  overflow: 'auto',
                }}
              >
                {formatDetail(detail.detail_json)}
              </pre>
            )}
          </>
        )}
      </Drawer>
    </TablePage>
  );
}
