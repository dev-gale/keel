import { PlusOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ProFormSelect,
  ProFormText,
} from '@ant-design/pro-components';
import { App, Button, Space, Tag, Typography } from 'antd';
import { useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import DeleteConfirm from '@/components/DeleteConfirm';
import EntityModalForm from '@/components/EntityModalForm';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { HTTP_METHOD_ENUM, STATUS_ENUM } from '@/constants/status';
import { errorMessage } from '@/utils/error';
import { buildPageQuery } from '@/utils/query';
import { apiRequest, type PageData } from '@/services/request';
import type { API } from '@/services/types';

const HTTP_METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'] as const;

const METHOD_COLORS: Record<string, string> = {
  GET: 'blue',
  POST: 'green',
  PUT: 'orange',
  PATCH: 'purple',
  DELETE: 'red',
};

const STATUS_OPTIONS = [
  { value: 'enabled', label: '启用' },
  { value: 'disabled', label: '停用' },
];

interface ApiFormValues {
  method: string;
  path: string;
  name: string;
  group_name?: string;
  status: API['status'];
}

export default function ApiPage() {
  const { message } = App.useApp();
  const actionRef = useRef<ActionType | null>(null);
  const [editing, setEditing] = useState<API | null>(null);
  const [formOpen, setFormOpen] = useState(false);

  const removeApi = async (record: API) => {
    try {
      await apiRequest<void>(`/apis/${record.id}`, { method: 'DELETE' });
      message.success('API 已删除');
      actionRef.current?.reload();
    } catch (error) {
      message.error(errorMessage(error));
    }
  };

  const columns: ProColumns<API>[] = [
    {
      title: '关键字',
      dataIndex: 'keyword',
      hideInTable: true,
      fieldProps: { placeholder: '路径 / 名称 / 分组' },
    },
    {
      title: '方法',
      dataIndex: 'method',
      width: 110,
      valueEnum: HTTP_METHOD_ENUM,
      render: (_, record) => (
        <Tag color={METHOD_COLORS[record.method] ?? 'default'}>
          {record.method}
        </Tag>
      ),
    },
    {
      title: '路径',
      dataIndex: 'path',
      search: false,
      ellipsis: true,
      render: (_, record) => <Typography.Text code>{record.path}</Typography.Text>,
    },
    { title: '名称', dataIndex: 'name', search: false, width: 200, ellipsis: true },
    { title: '分组', dataIndex: 'group_name', search: false, width: 160, ellipsis: true },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: STATUS_ENUM,
    },
    {
      title: '操作',
      valueType: 'option',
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
          <DeleteConfirm title="删除该 API 并解除菜单关联？" onConfirm={() => void removeApi(record)}>
            <Button type="link" size="small" danger>
              删除
            </Button>
          </DeleteConfirm>
        </Space>
      ),
    },
  ];

  return (
    <TablePage<API>
      table={{
        actionRef,
        columns,
        pagination: { defaultPageSize: 50 },
        request: async (params) => {
          const query = buildPageQuery(
            { ...params, page: params.current, page_size: params.pageSize },
            ['page', 'page_size', 'keyword', 'method', 'status'],
            {
              page: (value) => Number(value ?? 1),
              page_size: (value) => Number(value ?? 50),
              keyword: (value) => (typeof value === 'string' ? value.trim() : ''),
            },
          );
          const data = await apiRequest<PageData<API>>(`/apis?${query.toString()}`);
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
            新建 API
          </Button>,
        ],
      }}
    >
      <EntityModalForm<ApiFormValues>
        key={editing?.id ?? 'create'}
        open={formOpen}
        title={editing ? '编辑 API' : '新建 API'}
        labelCol={['HTTP 方法', '路由模板', '名称', '分组', '状态']}
        onCancel={() => setFormOpen(false)}
        initialValues={
          editing
            ? {
                method: editing.method,
                path: editing.path,
                name: editing.name,
                group_name: editing.group_name,
                status: editing.status,
              }
            : { method: 'GET', status: 'enabled' }
        }
        onFinish={async (values) => {
          try {
            await apiRequest<void>(editing ? `/apis/${editing.id}` : '/apis', {
              method: editing ? 'PUT' : 'POST',
              body: values,
            });
            message.success(editing ? 'API 已更新' : 'API 已创建');
            actionRef.current?.reload();
            return true;
          } catch (error) {
            message.error(errorMessage(error));
            return false;
          }
        }}
      >
        <ProFormSelect
          name="method"
          label="HTTP 方法"
          options={HTTP_METHODS.map((method) => ({ value: method, label: method }))}
          rules={[{ required: true, message: '请选择 HTTP 方法' }]}
        />
        <ProFormText
          name="path"
          label="路由模板"
          placeholder="/api/v1/..."
          rules={[
            { required: true, message: '请输入路由模板' },
            { pattern: /^\/api\/v1\//, message: '必须以 /api/v1/ 开头' },
          ]}
        />
        <ProFormText
          name="name"
          label="名称"
          rules={[{ required: true, message: '请输入名称' }]}
        />
        <ProFormText name="group_name" label="分组" placeholder="如 system:user" />
        <ProFormSelect name="status" label="状态" options={STATUS_OPTIONS} />
      </EntityModalForm>
    </TablePage>
  );
}
