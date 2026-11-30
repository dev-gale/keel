import { PlusOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ModalForm,
  ProFormDependency,
  ProFormSelect,
  ProFormSwitch,
  ProFormText,
  ProFormTreeSelect,
} from '@ant-design/pro-components';
import { Alert, App, Button, Divider, Drawer, Empty, Result, Space, Tag, Tree, TreeSelect } from 'antd';
import type { TreeDataNode } from 'antd';
import { useEffect, useMemo, useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import DeleteConfirm from '@/components/DeleteConfirm';
import StatusSwitch from '@/components/StatusSwitch';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { MODAL_MAX_WIDTH, MODAL_TOP, modalWidthFor } from '@/constants/modalWidth';
import { formLabelWidth } from '@/utils/formLabelWidth';
import { DATA_SCOPE_ENUM, STATUS_ENUM } from '@/constants/status';
import { apiRequest, type PageData } from '@/services/request';
import { errorMessage } from '@/utils/error';
import type { API, Menu, Org, Role, TableRequestParams, TreeSelectOption } from '@/services/types';

interface RoleFormValues {
  code: string;
  name: string;
  data_scope: Role['data_scope'];
  org_ids?: number[];
  status?: boolean;
}

interface CheckedKeys {
  checked: React.Key[];
  halfChecked: React.Key[];
}

const DATA_SCOPE_OPTIONS = [
  { label: '全部数据', value: 'all' },
  { label: '自定义组织', value: 'custom_org' },
  { label: '本组织', value: 'org' },
  { label: '本组织及下级', value: 'org_children' },
  { label: '仅本人', value: 'self' },
];

function textValue(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function toNumberKeys(keys: React.Key[]): number[] {
  return keys
    .map((key) => Number(key))
    .filter((key) => Number.isFinite(key));
}

function toMenuTreeNodes(menus: Menu[]): TreeDataNode[] {
  return menus.map((menu) => ({
    key: menu.id,
    title: menu.name,
    children: menu.children?.length ? toMenuTreeNodes(menu.children) : undefined,
  }));
}

function toOrgTreeNodes(orgs: Org[]): TreeSelectOption[] {
  return orgs.map((org) => ({
    label: org.name,
    value: org.id,
    children: org.children?.length ? toOrgTreeNodes(org.children) : undefined,
  }));
}

async function fetchRoles(params: TableRequestParams) {
  const query = new URLSearchParams();
  query.set('page', String(params.current ?? 1));
  query.set('page_size', String(params.pageSize ?? 20));
  const keyword = textValue(params.keyword).trim();
  if (keyword) query.set('keyword', keyword);
  const status = textValue(params.status);
  if (status) query.set('status', status);
  const page = await apiRequest<PageData<Role>>(`/roles?${query.toString()}`);
  return { data: page.items, total: page.total, success: true };
}

function RoleStatusSwitch({ record, onChanged }: { record: Role; onChanged: () => void }) {
  return (
    <StatusSwitch
      status={record.status}
      record={record}
      onToggle={async (next) => {
        await apiRequest<void>(`/roles/${record.id}/status`, {
          method: 'PUT',
          body: { status: next },
        });
        onChanged();
      }}
    />
  );
}

function RoleFormModal({
  record,
  onClose,
  onSaved,
}: {
  record?: Role;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();

  const handleFinish = async (values: RoleFormValues) => {
    const body = {
      code: values.code.trim(),
      name: values.name.trim(),
      data_scope: values.data_scope,
      org_ids: values.data_scope === 'custom_org' ? (values.org_ids ?? []) : [],
      status: values.status === false ? 'disabled' : 'enabled',
    };
    try {
      if (record) {
        await apiRequest<void>(`/roles/${record.id}`, { method: 'PUT', body });
        message.success('角色已更新');
      } else {
        await apiRequest<{ id: number }>('/roles', { method: 'POST', body });
        message.success('角色已创建');
      }
      onSaved();
      return true;
    } catch (error) {
      message.error(errorMessage(error));
      return false;
    }
  };

  return (
    <ModalForm<RoleFormValues>
      open
      title={record ? '编辑角色' : '新建角色'}
      layout="horizontal"
      labelAlign="right"
      labelCol={{ flex: formLabelWidth(['角色编码', '角色名称', '数据范围', '可见组织', '状态']) }}
      wrapperCol={{ flex: 'auto' }}
      modalProps={{
        destroyOnHidden: true,
        style: { top: MODAL_TOP },
        width: modalWidthFor(5),
        styles: { body: { maxWidth: MODAL_MAX_WIDTH } },
      }}
      initialValues={{
        code: record?.code,
        name: record?.name,
        data_scope: record?.data_scope ?? 'self',
        org_ids: record?.org_ids ?? [],
        status: record ? record.status === 'enabled' : true,
      }}
      onOpenChange={(visible) => {
        if (!visible) onClose();
      }}
      onFinish={handleFinish}
    >
      <ProFormText
        name="code"
        label="角色编码"
        placeholder="小写字母开头，如 system_auditor"
        rules={[
          { required: true, message: '请输入角色编码' },
          { pattern: /^[a-z][a-z0-9_:.-]{1,99}$/, message: '以小写字母开头，仅含小写字母、数字或 _ : . -' },
        ]}
      />
      <ProFormText
        name="name"
        label="角色名称"
        placeholder="请输入角色名称"
        rules={[{ required: true, message: '请输入角色名称' }]}
      />
      <ProFormSelect
        name="data_scope"
        label="数据范围"
        options={DATA_SCOPE_OPTIONS}
        rules={[{ required: true, message: '请选择数据范围' }]}
      />
      <ProFormDependency name={['data_scope']}>
        {({ data_scope }) =>
          data_scope === 'custom_org' ? (
            <ProFormTreeSelect
              name="org_ids"
              label="可见组织"
              placeholder="请选择组织"
              request={async () => toOrgTreeNodes(await apiRequest<Org[]>('/orgs'))}
              rules={[{ required: true, message: '请选择至少一个组织' }]}
              fieldProps={{
                treeCheckable: true,
                showCheckedStrategy: TreeSelect.SHOW_ALL,
                treeDefaultExpandAll: true,
                allowClear: true,
              }}
            />
          ) : null
        }
      </ProFormDependency>
      <ProFormSwitch name="status" label="状态" checkedChildren="启用" unCheckedChildren="停用" />
    </ModalForm>
  );
}

function MenuGrantDrawer({
  role,
  onClose,
  onSaved,
}: {
  role: Role;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();
  const [treeData, setTreeData] = useState<TreeDataNode[]>();
  const [menus, setMenus] = useState<Menu[]>([]);
  const [apis, setApis] = useState<API[]>([]);
  const [checkedKeys, setCheckedKeys] = useState<React.Key[]>([]);
  const [detailError, setDetailError] = useState(false);
  const [apisError, setApisError] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);

  // 抽屉挂载时加载菜单树与角色已授权菜单（列表接口不返回 menu_ids）。
  useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        const [menuList, detail, apiPage] = await Promise.all([
          apiRequest<Menu[]>('/menus'),
          apiRequest<Role>(`/roles/${role.id}`).catch(() => undefined),
          apiRequest<PageData<API>>('/apis?page_size=200').catch(() => undefined),
        ]);
        if (cancelled) return;
        setMenus(menuList);
        setTreeData(toMenuTreeNodes(menuList));
        if (detail) {
          setCheckedKeys(detail.menu_ids ?? []);
        } else {
          setDetailError(true);
        }
        if (apiPage) {
          setApis(apiPage.items);
        } else {
          setApisError(true);
        }
      } catch (error) {
        if (!cancelled) message.error(errorMessage(error));
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [role, message]);

  // 勾选菜单及其后代菜单关联的 API 即为该角色最终可访问的接口集合。
  const grantedAPIs = useMemo(() => {
    const selected = new Set(toNumberKeys(checkedKeys));
    const apiIDs = new Set<number>();
    const walk = (nodes: Menu[], inherited: boolean) => {
      for (const node of nodes) {
        const active = inherited || selected.has(node.id);
        if (active) for (const id of node.api_ids ?? []) apiIDs.add(id);
        if (node.children?.length) walk(node.children, active);
      }
    };
    walk(menus, false);
    return apis.filter((api) => apiIDs.has(api.id));
  }, [menus, apis, checkedKeys]);

  const handleCheck = (checked: React.Key[] | CheckedKeys) => {
    setCheckedKeys(Array.isArray(checked) ? checked : checked.checked);
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await apiRequest<void>(`/roles/${role.id}/menus`, {
        method: 'PUT',
        body: { menu_ids: toNumberKeys(checkedKeys) },
      });
      message.success('菜单授权已保存');
      onSaved();
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Drawer
      open
      size={640}
      title={`菜单授权 - ${role.name}`}
      destroyOnHidden
      onClose={onClose}
      loading={loading}
      footer={
        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
          <Button onClick={onClose}>取消</Button>
          <Button type="primary" loading={saving} disabled={detailError} onClick={handleSave}>
            保存
          </Button>
        </div>
      }
    >
      {detailError ? (
        <Result
          status="error"
          title="角色详情加载失败"
          subTitle="无法读取该角色已授权的菜单，为防止误清空授权已禁用保存，请稍后重试。"
        />
      ) : (
        <>
          <div style={{ maxHeight: '45vh', overflow: 'auto', border: '1px solid var(--ant-color-border-secondary)', borderRadius: 6, padding: 8 }}>
            {treeData?.length ? (
              <Tree
                checkable
                defaultExpandAll
                treeData={treeData}
                checkedKeys={checkedKeys}
                onCheck={handleCheck}
              />
            ) : (
              !loading && <Empty description="暂无菜单" />
            )}
          </div>
          <Divider style={{ marginTop: 24 }}>
            该角色最终可访问的 API（{grantedAPIs.length}）
          </Divider>
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 12 }}
            title="系统按「角色 → 菜单 → API」逐请求校验；未勾选菜单下的 API 会返回 403。"
          />
          {apisError && <Alert type="warning" showIcon style={{ marginBottom: 12 }} title="API 清单加载失败" />}
          {grantedAPIs.length ? (
            <div style={{ maxHeight: '22vh', overflow: 'auto' }}>
              <Space direction="vertical" size={4} style={{ width: '100%' }}>
                {grantedAPIs.map((api) => (
                  <Tag key={api.id} color={api.method === 'GET' ? 'blue' : api.method === 'DELETE' ? 'red' : 'green'}>
                    {api.method} {api.path}
                  </Tag>
                ))}
              </Space>
            </div>
          ) : (
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description={apisError ? 'API 清单加载失败，无法确认可访问接口' : '未勾选任何菜单，该角色无法访问业务接口'}
            />
          )}
        </>
      )}
    </Drawer>
  );
}

export default function RolePage() {
  const actionRef = useRef<ActionType | null>(null);
  const { message } = App.useApp();
  const [form, setForm] = useState<{ open: boolean; record?: Role }>({ open: false });
  const [grantRole, setGrantRole] = useState<Role>();

  const removeRole = async (id: number) => {
    try {
      await apiRequest<void>(`/roles/${id}`, { method: 'DELETE' });
      message.success('角色已删除');
      actionRef.current?.reload();
    } catch (error) {
      message.error(errorMessage(error));
    }
  };

  const columns: ProColumns<Role>[] = [
    {
      title: '关键词',
      dataIndex: 'keyword',
      hideInTable: true,
      fieldProps: { placeholder: '角色编码 / 名称' },
    },
    { title: '角色编码', dataIndex: 'code', width: 180, copyable: true },
    { title: '角色名称', dataIndex: 'name', width: 160 },
    {
      title: '数据范围',
      dataIndex: 'data_scope',
      width: 140,
      valueEnum: DATA_SCOPE_ENUM,
      search: false,
    },
    { title: '用户数', dataIndex: 'user_count', width: 100, search: false },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: STATUS_ENUM,
      render: (_, record) => (
        <RoleStatusSwitch record={record} onChanged={() => actionRef.current?.reload()} />
      ),
    },
    {
      title: '创建时间',
      dataIndex: 'created_at',
      valueType: 'dateTime',
      width: 180,
      search: false,
    },
    {
      title: '操作',
      valueType: 'option',
      fixed: 'right',
      width: actionColumnWidth(['编辑', '菜单授权', '删除']),
      render: (_, record) => [
        <Button
          key="edit"
          type="link"
          size="small"
          onClick={() => setForm({ open: true, record })}
        >
          编辑
        </Button>,
        <Button key="menus" type="link" size="small" onClick={() => setGrantRole(record)}>
          菜单授权
        </Button>,
        <DeleteConfirm key="delete" title="删除该角色？" onConfirm={() => removeRole(record.id)}>
          <Button type="link" size="small" danger>
            删除
          </Button>
        </DeleteConfirm>,
      ],
    },
  ];

  return (
    <TablePage<Role>
      table={{
        actionRef,
        columns,
        request: fetchRoles,
        onRequestError: (error) => message.error(error.message),
        toolBarRender: () => [
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => setForm({ open: true })}
          >
            新建角色
          </Button>,
        ],
      }}
    >
      {form.open && (
        <RoleFormModal
          record={form.record}
          onClose={() => setForm({ open: false })}
          onSaved={() => {
            setForm({ open: false });
            actionRef.current?.reload();
          }}
        />
      )}
      {grantRole && (
        <MenuGrantDrawer
          role={grantRole}
          onClose={() => setGrantRole(undefined)}
          onSaved={() => {
            setGrantRole(undefined);
            actionRef.current?.reload();
          }}
        />
      )}
    </TablePage>
  );
}
