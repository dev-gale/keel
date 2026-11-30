import { PlusOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ModalForm,
  ProFormSelect,
  ProFormSwitch,
  ProFormText,
  ProFormTreeSelect,
} from '@ant-design/pro-components';
import { App, Button, Dropdown, Space, Tag } from 'antd';
import { useModel } from '@umijs/max';
import { useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import StatusSwitch from '@/components/StatusSwitch';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { MODAL_MAX_WIDTH, MODAL_TOP, modalWidthFor } from '@/constants/modalWidth';
import { formLabelWidth } from '@/utils/formLabelWidth';
import { PASSWORD_RULES } from '@/constants/password';
import { STATUS_ENUM } from '@/constants/status';
import { apiRequest, type PageData } from '@/services/request';
import { errorMessage } from '@/utils/error';
import type { Org, TableRequestParams, TreeSelectOption, User } from '@/services/types';

interface SelectOption {
  label: string;
  value: number;
}

interface OptionView {
  id: number;
  label: string;
  status: string;
}

interface UserFormValues {
  username: string;
  password?: string;
  confirm_password?: string;
  nickname?: string;
  email?: string;
  phone?: string;
  org_id?: number;
  role_ids?: number[];
  position_ids?: number[];
  status?: boolean;
}

function textValue(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

async function fetchUsers(params: TableRequestParams) {
  const query = new URLSearchParams();
  query.set('page', String(params.current ?? 1));
  query.set('page_size', String(params.pageSize ?? 20));
  const keyword = textValue(params.keyword).trim();
  if (keyword) query.set('keyword', keyword);
  const status = textValue(params.status);
  if (status) query.set('status', status);
  const page = await apiRequest<PageData<User>>(`/users?${query.toString()}`);
  return { data: page.items, total: page.total, success: true };
}

/** F-20：下拉走 options 端点远程搜索（keyword 防抖触发），默认仅启用项；ids 兜底回显已选停用项。 */
async function loadRoleOptions(keyword: unknown, ids: number[] = []): Promise<SelectOption[]> {
  const query = new URLSearchParams();
  const kw = typeof keyword === 'string' ? keyword.trim() : '';
  if (kw) query.set('keyword', kw);
  if (ids.length) query.set('ids', ids.join(','));
  const items = await apiRequest<OptionView[]>(`/roles/options?${query.toString()}`);
  return items.map((item) => ({ label: item.label, value: item.id }));
}

async function loadPositionOptions(keyword: unknown, ids: number[] = []): Promise<SelectOption[]> {
  const query = new URLSearchParams();
  const kw = typeof keyword === 'string' ? keyword.trim() : '';
  if (kw) query.set('keyword', kw);
  if (ids.length) query.set('ids', ids.join(','));
  const items = await apiRequest<OptionView[]>(`/positions/options?${query.toString()}`);
  return items.map((item) => ({ label: item.label, value: item.id }));
}

function toOrgOptions(orgs: Org[]): TreeSelectOption[] {
  return orgs.map((org) => ({
    label: org.name,
    value: org.id,
    children: org.children?.length ? toOrgOptions(org.children) : undefined,
  }));
}

async function loadOrgOptions(): Promise<TreeSelectOption[]> {
  return toOrgOptions(await apiRequest<Org[]>('/orgs'));
}

/** 列表内联状态开关（F-56），成功后由父组件刷新表格。 */
function UserStatusSwitch({
  record,
  isSelf,
  onChanged,
}: {
  record: User;
  isSelf: boolean;
  onChanged: () => void;
}) {
  return (
    <StatusSwitch
      status={record.status}
      record={record}
      disabledReason={isSelf ? '不能停用当前登录账号' : undefined}
      onToggle={async (next) => {
        await apiRequest<void>(`/users/${record.id}/status`, {
          method: 'PUT',
          body: { status: next },
        });
        onChanged();
      }}
    />
  );
}

function UserFormModal({
  record,
  onClose,
  onSaved,
}: {
  record?: User;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();

  const handleFinish = async (values: UserFormValues) => {
    const body = {
      username: values.username.trim(),
      nickname: values.nickname?.trim() ?? '',
      email: values.email?.trim() ?? '',
      phone: values.phone?.trim() ?? '',
      org_id: values.org_id ?? null,
      status: values.status === false ? 'disabled' : 'enabled',
      role_ids: values.role_ids ?? [],
      position_ids: values.position_ids ?? [],
    };
    try {
      if (record) {
        await apiRequest<void>(`/users/${record.id}`, { method: 'PUT', body });
        message.success('用户已更新');
      } else {
        await apiRequest<{ id: number }>('/users', {
          method: 'POST',
          body: { ...body, password: values.password ?? '' },
        });
        message.success('用户已创建');
      }
      onSaved();
      return true;
    } catch (error) {
      message.error(errorMessage(error));
      return false;
    }
  };

  return (
    <ModalForm<UserFormValues>
      open
      title={record ? '编辑用户' : '新建用户'}
      layout="horizontal"
      labelAlign="right"
      labelCol={{ flex: formLabelWidth(['用户名', '初始密码', '昵称', '邮箱', '手机号', '所属组织', '角色', '职位', '状态']) }}
      wrapperCol={{ flex: 'auto' }}
      modalProps={{
        destroyOnHidden: true,
        style: { top: MODAL_TOP },
        width: modalWidthFor(9),
        styles: { body: { maxWidth: MODAL_MAX_WIDTH } },
      }}
      initialValues={{
        username: record?.username,
        nickname: record?.nickname,
        email: record?.email,
        phone: record?.phone,
        org_id: record?.org_id ?? undefined,
        role_ids: record?.role_ids ?? [],
        position_ids: record?.position_ids ?? [],
        status: record ? record.status === 'enabled' : true,
      }}
      onOpenChange={(visible) => {
        if (!visible) onClose();
      }}
      onFinish={handleFinish}
    >
      <ProFormText
        name="username"
        label="用户名"
        placeholder="3-64 位字母、数字或 . _ -"
        rules={[
          { required: true, message: '请输入用户名' },
          { pattern: /^[a-zA-Z0-9_.-]{3,64}$/, message: '仅支持字母、数字、点、下划线或中划线' },
        ]}
      />
      {!record && (
        <ProFormText.Password
          name="password"
          label="初始密码"
          rules={PASSWORD_RULES}
          placeholder="请输入初始密码"
        />
      )}
      {!record && (
        <ProFormText.Password
          name="confirm_password"
          label="确认密码"
          dependencies={['password']}
          placeholder="请再次输入初始密码"
          rules={[
            { required: true, message: '请再次输入初始密码' },
            ({ getFieldValue }) => ({
              validator(_, value) {
                if (!value || getFieldValue('password') === value) return Promise.resolve();
                return Promise.reject(new Error('两次输入的密码不一致'));
              },
            }),
          ]}
        />
      )}
      <ProFormText name="nickname" label="昵称" placeholder="请输入昵称" />
      <ProFormText
        name="email"
        label="邮箱"
        placeholder="请输入邮箱"
        rules={[{ type: 'email', message: '邮箱格式不正确' }]}
      />
      <ProFormText name="phone" label="手机号" placeholder="请输入手机号" />
      <ProFormTreeSelect
        name="org_id"
        label="所属组织"
        request={loadOrgOptions}
        placeholder="请选择组织"
        fieldProps={{ allowClear: true, showSearch: true, treeNodeFilterProp: 'label' }}
      />
      <ProFormSelect
        name="role_ids"
        label="角色"
        mode="multiple"
        showSearch
        request={(params) => loadRoleOptions(params.keyWords, record?.role_ids)}
        params={{ ids: record?.role_ids }}
        fieldProps={{ debounceTime: 300, filterOption: false }}
        placeholder="输入名称搜索角色"
      />
      <ProFormSelect
        name="position_ids"
        label="职位"
        mode="multiple"
        showSearch
        request={(params) => loadPositionOptions(params.keyWords, record?.position_ids)}
        params={{ ids: record?.position_ids }}
        fieldProps={{ debounceTime: 300, filterOption: false }}
        placeholder="输入名称搜索职位"
      />
      <ProFormSwitch name="status" label="状态" checkedChildren="启用" unCheckedChildren="停用" />
    </ModalForm>
  );
}

function ResetPasswordModal({
  user,
  onClose,
  onSaved,
}: {
  user: User;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();

  return (
    <ModalForm<{ password: string; confirm_password: string }>
      open
      title={`重置密码 - ${user.username}`}
      layout="horizontal"
      labelAlign="right"
      labelCol={{ flex: formLabelWidth(['新密码', '确认新密码']) }}
      wrapperCol={{ flex: 'auto' }}
      modalProps={{
        destroyOnHidden: true,
        style: { top: MODAL_TOP },
        width: modalWidthFor(1),
        styles: { body: { maxWidth: MODAL_MAX_WIDTH } },
      }}
      onOpenChange={(visible) => {
        if (!visible) onClose();
      }}
      onFinish={async (values) => {
        try {
          await apiRequest<void>(`/users/${user.id}/reset-password`, {
            method: 'POST',
            body: { password: values.password },
          });
          message.success('密码已重置');
          onSaved();
          return true;
        } catch (error) {
          message.error(errorMessage(error));
          return false;
        }
      }}
    >
      <ProFormText.Password
        name="password"
        label="新密码"
        rules={PASSWORD_RULES}
        placeholder="请输入新密码"
      />
      <ProFormText.Password
        name="confirm_password"
        label="确认新密码"
        dependencies={['password']}
        placeholder="请再次输入新密码"
        rules={[
          { required: true, message: '请再次输入新密码' },
          ({ getFieldValue }) => ({
            validator(_, value) {
              if (!value || getFieldValue('password') === value) return Promise.resolve();
              return Promise.reject(new Error('两次输入的密码不一致'));
            },
          }),
        ]}
      />
    </ModalForm>
  );
}

export default function UserPage() {
  const actionRef = useRef<ActionType | null>(null);
  const { message, modal } = App.useApp();
  const { initialState } = useModel('@@initialState');
  const currentUserId = initialState?.profile?.user.id;
  const [form, setForm] = useState<{ open: boolean; record?: User }>({ open: false });
  const [resetUser, setResetUser] = useState<User>();

  const runPost = async (path: string, okMessage: string) => {
    try {
      await apiRequest<void>(path, { method: 'POST' });
      message.success(okMessage);
      actionRef.current?.reload();
    } catch (error) {
      message.error(errorMessage(error));
    }
  };

  const removeUser = async (id: number) => {
    try {
      await apiRequest<void>(`/users/${id}`, { method: 'DELETE' });
      message.success('用户已删除');
      actionRef.current?.reload();
    } catch (error) {
      message.error(errorMessage(error));
    }
  };

  const columns: ProColumns<User>[] = [
    {
      title: '关键词',
      dataIndex: 'keyword',
      hideInTable: true,
      fieldProps: { placeholder: '用户名 / 昵称' },
    },
    { title: '用户名', dataIndex: 'username', width: 120, copyable: true },
    { title: '昵称', dataIndex: 'nickname', width: 90 },
    { title: '邮箱', dataIndex: 'email', width: 150, ellipsis: true },
    { title: '手机号', dataIndex: 'phone', width: 110 },
    { title: '所属组织', dataIndex: 'org_name', width: 110, search: false },
    {
      title: '角色',
      dataIndex: 'role_names',
      search: false,
      render: (_, record) =>
        record.role_names?.length ? (
          <Space size={[0, 4]} wrap>
            {record.role_names.map((name) => (
              <Tag key={name}>{name}</Tag>
            ))}
          </Space>
        ) : (
          '-'
        ),
    },
    {
      title: '职位',
      dataIndex: 'position_names',
      search: false,
      render: (_, record) =>
        record.position_names?.length ? (
          <Space size={[0, 4]} wrap>
            {record.position_names.map((name) => (
              <Tag key={name}>{name}</Tag>
            ))}
          </Space>
        ) : (
          '-'
        ),
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: STATUS_ENUM,
      render: (_, record) => (
        <UserStatusSwitch
          record={record}
          isSelf={record.id === currentUserId}
          onChanged={() => actionRef.current?.reload()}
        />
      ),
    },
    {
      title: '创建时间',
      dataIndex: 'created_at',
      valueType: 'dateTime',
      width: 165,
      search: false,
    },
    {
      title: '操作',
      valueType: 'option',
      fixed: 'right',
      width: actionColumnWidth(['编辑', '重置密码', '更多']),
      render: (_, record) => [
        <Button
          key="edit"
          type="link"
          size="small"
          onClick={() => setForm({ open: true, record })}
        >
          编辑
        </Button>,
        <Button key="reset" type="link" size="small" onClick={() => setResetUser(record)}>
          重置密码
        </Button>,
        <Dropdown
          key="more"
          menu={{
            items: [
              { key: 'revoke', label: '撤销会话' },
              { key: 'mfa', label: '重置 MFA' },
              { type: 'divider' },
              { key: 'delete', label: '删除', danger: true },
            ],
            onClick: ({ key }) => {
              if (key === 'revoke') {
                modal.confirm({
                  title: `撤销用户「${record.username}」的所有会话？`,
                  content: '该用户所有设备将被强制下线',
                  okText: '撤销',
                  okButtonProps: { danger: true },
                  onOk: () => runPost(`/users/${record.id}/revoke-sessions`, '会话已撤销'),
                });
                return;
              }
              if (key === 'mfa') {
                modal.confirm({
                  title: `重置用户「${record.username}」的 MFA？`,
                  content: '该用户下次登录需重新绑定验证器',
                  okText: '重置',
                  okButtonProps: { danger: true },
                  onOk: () => runPost(`/users/${record.id}/mfa/reset`, 'MFA 已重置'),
                });
                return;
              }
              if (key === 'delete') {
                modal.confirm({
                  title: `删除用户「${record.username}」？`,
                  content: '删除后不可恢复',
                  okText: '删除',
                  okButtonProps: { danger: true },
                  onOk: () => removeUser(record.id),
                });
              }
            },
          }}
        >
          <Button type="link" size="small">
            更多
          </Button>
        </Dropdown>,
      ],
    },
  ];

  return (
    <TablePage<User>
      table={{
        actionRef,
        columns,
        request: fetchUsers,
        onRequestError: (error) => message.error(error.message),
        toolBarRender: () => [
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => setForm({ open: true })}
          >
            新建用户
          </Button>,
        ],
      }}
    >
      {form.open && (
        <UserFormModal
          record={form.record}
          onClose={() => setForm({ open: false })}
          onSaved={() => {
            setForm({ open: false });
            actionRef.current?.reload();
          }}
        />
      )}
      {resetUser && (
        <ResetPasswordModal
          user={resetUser}
          onClose={() => setResetUser(undefined)}
          onSaved={() => {
            setResetUser(undefined);
            actionRef.current?.reload();
          }}
        />
      )}
    </TablePage>
  );
}
