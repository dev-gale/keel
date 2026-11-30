import { PlusOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ProFormDigit,
  ProFormSelect,
  ProFormText,
  ProFormTreeSelect,
} from '@ant-design/pro-components';
import { App, Button, Space } from 'antd';
import type { Key } from 'react';
import { useCallback, useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import DeleteConfirm from '@/components/DeleteConfirm';
import EntityModalForm from '@/components/EntityModalForm';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { STATUS_ENUM } from '@/constants/status';
import { errorMessage } from '@/utils/error';
import { apiRequest } from '@/services/request';
import type { Org } from '@/services/types';

const STATUS_OPTIONS = [
  { value: 'enabled', label: '启用' },
  { value: 'disabled', label: '停用' },
];

const CODE_RULE = /^[a-z][a-z0-9_:.-]{1,99}$/;

interface TreeNodeOption {
  title: string;
  value: number;
  children?: TreeNodeOption[];
}

interface OrgFormValues {
  parent_id?: number;
  name: string;
  code: string;
  sort: number;
  status: Org['status'];
}

function messageOf(error: unknown): string {
  return errorMessage(error);
}

function toTreeOptions(nodes: Org[], excludeId?: number): TreeNodeOption[] {
  return nodes
    .filter((node) => node.id !== excludeId)
    .map((node) => {
      const children = node.children ? toTreeOptions(node.children, excludeId) : [];
      return {
        title: node.name,
        value: node.id,
        children: children.length > 0 ? children : undefined,
      };
    });
}

function collectParentIds(nodes: Org[], acc: number[] = []): number[] {
  for (const node of nodes) {
    if (node.children?.length) {
      acc.push(node.id);
      collectParentIds(node.children, acc);
    }
  }
  return acc;
}

export default function OrgPage() {
  const { message } = App.useApp();
  const actionRef = useRef<ActionType | null>(null);
  const expandedInitRef = useRef(false);
  const [orgs, setOrgs] = useState<Org[]>([]);
  const [expandedRowKeys, setExpandedRowKeys] = useState<readonly Key[]>([]);
  const [editing, setEditing] = useState<Org | null>(null);
  const [formOpen, setFormOpen] = useState(false);

  /** 加载整棵组织树；失败时提示并返回空数组，避免 ProTable 静默失败。 */
  const loadOrgs = useCallback(async () => {
    try {
      const data = await apiRequest<Org[]>('/orgs');
      setOrgs(data);
      // 仅在首次加载时全部展开，之后保留用户的折叠状态
      if (!expandedInitRef.current) {
        expandedInitRef.current = true;
        setExpandedRowKeys(collectParentIds(data));
      }
      return data;
    } catch (error) {
      message.error(messageOf(error));
      return [];
    }
  }, [message]);

  const removeOrg = async (record: Org) => {
    try {
      await apiRequest<void>(`/orgs/${record.id}`, { method: 'DELETE' });
      message.success('组织已删除');
      actionRef.current?.reload();
      await loadOrgs();
    } catch (error) {
      message.error(messageOf(error));
    }
  };

  const columns: ProColumns<Org>[] = [
    {
      title: '组织名称',
      dataIndex: 'name',
      render: (dom) => <strong>{dom}</strong>,
    },
    {
      title: '编码',
      dataIndex: 'code',
      width: 220,
      render: (dom) => <span style={{ fontFamily: 'monospace' }}>{dom}</span>,
    },
    { title: '排序', dataIndex: 'sort', width: 90 },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: STATUS_ENUM,
    },
    {
      title: '操作',
      valueType: 'option',
      fixed: 'right',
      width: actionColumnWidth(['编辑', '删除', '更多']),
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
          <DeleteConfirm
            title="删除该组织？请先移除子组织并解除用户绑定"
            onConfirm={() => void removeOrg(record)}
          >
            <Button type="link" size="small" danger>
              删除
            </Button>
          </DeleteConfirm>
        </Space>
      ),
    },
  ];

  return (
    <TablePage<Org>
      table={{
        actionRef,
        columns,
        search: false,
        pagination: false,
        expandable: {
          expandedRowKeys,
          onExpandedRowsChange: (keys) => setExpandedRowKeys(keys),
        },
        request: async () => {
          const data = await loadOrgs();
          return { data, success: true, total: data.length };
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
            新建组织
          </Button>,
        ],
      }}
    >
      <EntityModalForm<OrgFormValues>
        key={editing?.id ?? 'create'}
        open={formOpen}
        title={editing ? '编辑组织' : '新建组织'}
        labelCol={['上级组织', '名称', '编码', '排序', '状态']}
        onCancel={() => setFormOpen(false)}
        initialValues={
          editing
            ? {
                parent_id: editing.parent_id ?? undefined,
                name: editing.name,
                code: editing.code,
                sort: editing.sort,
                status: editing.status,
              }
            : { sort: 0, status: 'enabled' }
        }
        onFinish={async (values) => {
          try {
            await apiRequest<void>(editing ? `/orgs/${editing.id}` : '/orgs', {
              method: editing ? 'PUT' : 'POST',
              body: { ...values, parent_id: values.parent_id ?? null },
            });
            message.success(editing ? '组织已更新' : '组织已创建');
            actionRef.current?.reload();
            await loadOrgs();
            return true;
          } catch (error) {
            message.error(messageOf(error));
            return false;
          }
        }}
      >
        <ProFormTreeSelect
          name="parent_id"
          label="上级组织"
          placeholder="不选则为根组织"
          allowClear
          fieldProps={{
            treeDefaultExpandAll: true,
            treeData: toTreeOptions(orgs, editing?.id),
          }}
        />
        <ProFormText
          name="name"
          label="名称"
          rules={[{ required: true, message: '请输入组织名称' }]}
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
