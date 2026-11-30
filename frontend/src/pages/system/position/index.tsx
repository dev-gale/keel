import { PlusOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ProFormDigit,
  ProFormSelect,
  ProFormText,
} from '@ant-design/pro-components';
import { App, Button, Space, Typography } from 'antd';
import { useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import DeleteConfirm from '@/components/DeleteConfirm';
import EntityModalForm from '@/components/EntityModalForm';
import StatusSwitch from '@/components/StatusSwitch';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { STATUS_ENUM } from '@/constants/status';
import { errorMessage } from '@/utils/error';
import { buildPageQuery } from '@/utils/query';
import { apiRequest, type PageData } from '@/services/request';
import type { Position } from '@/services/types';

const STATUS_OPTIONS = [
  { value: 'enabled', label: '启用' },
  { value: 'disabled', label: '停用' },
];

const CODE_RULE = /^[a-z][a-z0-9_:.-]{1,99}$/;

interface PositionFormValues {
  code: string;
  name: string;
  sort: number;
  status: Position['status'];
}

export default function PositionPage() {
  const { message } = App.useApp();
  const actionRef = useRef<ActionType | null>(null);
  const [editing, setEditing] = useState<Position | null>(null);
  const [formOpen, setFormOpen] = useState(false);

  const removePosition = async (record: Position) => {
    try {
      await apiRequest<void>(`/positions/${record.id}`, { method: 'DELETE' });
      message.success('职位已删除');
      actionRef.current?.reload();
    } catch (error) {
      message.error(errorMessage(error));
    }
  };

  // 无专用 status 端点，沿用原接口 PUT /positions/:id 全量更新启停
  const toggleStatus = async (record: Position, next: Position['status']) => {
    await apiRequest<void>(`/positions/${record.id}`, {
      method: 'PUT',
      body: { code: record.code, name: record.name, sort: record.sort, status: next },
    });
    actionRef.current?.reload();
  };

  const columns: ProColumns<Position>[] = [
    {
      title: '关键字',
      dataIndex: 'keyword',
      hideInTable: true,
      fieldProps: { placeholder: '职位名称 / 编码' },
    },
    {
      title: '职位名称',
      dataIndex: 'name',
      search: false,
    },
    {
      title: '编码',
      dataIndex: 'code',
      width: 220,
      search: false,
      render: (dom) => <Typography.Text code>{dom}</Typography.Text>,
    },
    { title: '排序', dataIndex: 'sort', width: 90, search: false },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: STATUS_ENUM,
      render: (_, record) => (
        <StatusSwitch
          status={record.status}
          record={record}
          onToggle={(next) => toggleStatus(record, next)}
        />
      ),
    },
    {
      title: '操作',
      valueType: 'option',
      fixed: 'right',
      width: actionColumnWidth(['编辑', '删除']),
      render: (_, record) => (
        <Space size={0}>
          <Button
            type="link"
            size="small"
            onClick={() => {
              setEditing(record);
              setFormOpen(true);
            }}
          >
            编辑
          </Button>
          <DeleteConfirm title="删除该职位？" onConfirm={() => void removePosition(record)}>
            <Button type="link" size="small" danger>
              删除
            </Button>
          </DeleteConfirm>
        </Space>
      ),
    },
  ];

  return (
    <TablePage<Position>
      table={{
        actionRef,
        columns,
        pagination: { defaultPageSize: 50 },
        request: async (params) => {
          const query = buildPageQuery(
            { ...params, page: params.current, page_size: params.pageSize },
            ['page', 'page_size', 'keyword', 'status'],
            {
              page: (value) => Number(value ?? 1),
              page_size: (value) => Number(value ?? 50),
              keyword: (value) => (typeof value === 'string' ? value.trim() : ''),
            },
          );
          const data = await apiRequest<PageData<Position>>(`/positions?${query.toString()}`);
          return { data: data.items, success: true, total: data.total };
        },
        toolBarRender: () => [
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              setEditing(null);
              setFormOpen(true);
            }}
          >
            新建职位
          </Button>,
        ],
      }}
    >
      <EntityModalForm<PositionFormValues>
        key={editing?.id ?? 'create'}
        open={formOpen}
        title={editing ? '编辑职位' : '新建职位'}
        labelCol={['名称', '编码', '排序', '状态']}
        onCancel={() => setFormOpen(false)}
        initialValues={
          editing
            ? {
                code: editing.code,
                name: editing.name,
                sort: editing.sort,
                status: editing.status,
              }
            : { sort: 0, status: 'enabled' }
        }
        onFinish={async (values) => {
          try {
            await apiRequest<void>(editing ? `/positions/${editing.id}` : '/positions', {
              method: editing ? 'PUT' : 'POST',
              body: values,
            });
            message.success(editing ? '职位已更新' : '职位已创建');
            actionRef.current?.reload();
            return true;
          } catch (error) {
            message.error(errorMessage(error));
            return false;
          }
        }}
      >
        <ProFormText
          name="name"
          label="名称"
          rules={[{ required: true, message: '请输入职位名称' }]}
        />
        <ProFormText
          name="code"
          label="编码"
          placeholder="小写字母开头"
          rules={[
            { required: true, message: '请输入编码' },
            { pattern: CODE_RULE, message: '小写字母开头，可含小写字母、数字、: . _ -' },
          ]}
        />
        <ProFormDigit name="sort" label="排序" min={0} fieldProps={{ precision: 0 }} />
        <ProFormSelect name="status" label="状态" options={STATUS_OPTIONS} />
      </EntityModalForm>
    </TablePage>
  );
}
