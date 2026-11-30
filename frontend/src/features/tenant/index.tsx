import { LoginOutlined, PlusOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ModalForm,
  ProFormDateTimePicker,
  ProFormSelect,
  ProFormText,
  ProFormTextArea,
  ProTable,
} from '@ant-design/pro-components';
import { useModel } from '@umijs/max';
import { App, Button, Result, Space, Typography } from 'antd';
import dayjs from 'dayjs';
import { useCallback, useEffect, useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import { STATUS_ENUM } from '@/constants/status';
import type { InitialState } from '@/services/access';
import { isSuper } from '@/services/access';
import { apiRequest, switchTenant } from '@/services/request';
import type { Tenant, TenantPackage } from '@/services/types';

const STATUS_OPTIONS = [
  { value: 'enabled', label: '启用' },
  { value: 'disabled', label: '停用' },
];

const CODE_RULE = /^[a-z][a-z0-9_:.-]{1,99}$/;
const USERNAME_RULE = /^[a-zA-Z0-9_.-]{3,64}$/;

interface PackageFormValues {
  name: string;
  code: string;
  limits_json?: string;
  status: TenantPackage['status'];
}

interface TenantFormValues {
  name: string;
  package_id?: number;
  status: Tenant['status'];
  expires_at?: dayjs.Dayjs;
}

interface CreateTenantFormValues {
  name: string;
  code: string;
  package_id?: number;
  org_name?: string;
  admin_username: string;
  admin_password: string;
  admin_nickname?: string;
}

function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : '请求失败';
}

/** 后端以 "YYYY-MM-DD HH:mm:ss" 返回时间，先归一化再交给 dayjs。 */
function toDayjs(value?: string | null): dayjs.Dayjs | undefined {
  if (!value) return undefined;
  return dayjs(value.replace(' ', 'T'));
}

function TenantSections() {
  const { message } = App.useApp();
  const packageRef = useRef<ActionType | null>(null);
  const tenantRef = useRef<ActionType | null>(null);
  const [packages, setPackages] = useState<TenantPackage[]>([]);
  const [packageEditing, setPackageEditing] = useState<TenantPackage | null>(null);
  const [packageOpen, setPackageOpen] = useState(false);
  const [tenantEditing, setTenantEditing] = useState<Tenant | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [enteringId, setEnteringId] = useState<number | null>(null);

  const loadPackages = useCallback(async () => {
    const data = await apiRequest<TenantPackage[]>('/tenant-packages');
    setPackages(data);
    return data;
  }, []);

  useEffect(() => {
    void loadPackages().catch((error: unknown) => message.error(messageOf(error)));
  }, [loadPackages, message]);

  const packageName = (packageId?: number | null) => {
    if (!packageId) return '-';
    const found = packages.find((item) => item.id === packageId);
    return found ? found.name : `#${packageId}`;
  };

  const enterTenant = async (tenant: Tenant) => {
    setEnteringId(tenant.id);
    try {
      await switchTenant(tenant.id);
      window.location.assign('/dashboard');
    } catch (error) {
      message.error(messageOf(error));
      setEnteringId(null);
    }
  };

  const packageColumns: ProColumns<TenantPackage>[] = [
    { title: '套餐名称', dataIndex: 'name' },
    {
      title: '编码',
      dataIndex: 'code',
      width: 200,
      render: (dom) => <Typography.Text code>{dom}</Typography.Text>,
    },
    {
      title: '配额',
      dataIndex: 'limits_json',
      ellipsis: true,
      render: (dom) => <Typography.Text type="secondary">{dom}</Typography.Text>,
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: STATUS_ENUM,
    },
    {
      title: '操作',
      valueType: 'option',
      width: 100,
      render: (_, record) => [
        <Button
          key="edit"
          type="link"
          size="small"
          onClick={() => {
            setPackageEditing(record);
            setPackageOpen(true);
          }}
        >
          编辑
        </Button>,
      ],
    },
  ];

  const tenantColumns: ProColumns<Tenant>[] = [
    {
      title: '租户名称',
      dataIndex: 'name',
      render: (dom, record) => (
        <Space orientation="vertical" size={0}>
          <strong>{dom}</strong>
          <Typography.Text type="secondary">{record.code}</Typography.Text>
        </Space>
      ),
    },
    {
      title: '套餐',
      dataIndex: 'package_id',
      width: 180,
      render: (_, record) => packageName(record.package_id),
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: STATUS_ENUM,
    },
    {
      title: '到期时间',
      dataIndex: 'expires_at',
      width: 200,
      render: (_, record) => record.expires_at || '-',
    },
    {
      title: '操作',
      valueType: 'option',
      width: 190,
      render: (_, record) => [
        <Button
          key="enter"
          type="link"
          size="small"
          icon={<LoginOutlined />}
          loading={enteringId === record.id}
          onClick={() => void enterTenant(record)}
        >
          进入租户
        </Button>,
        <Button key="edit" type="link" size="small" onClick={() => setTenantEditing(record)}>
          编辑
        </Button>,
      ],
    },
  ];

  return (
    <TablePage<TenantPackage>
      title="租户管理"
      subTitle="套餐定义租户配额；租户以编码登录，数据始终绑定会话 tenant_id"
      table={{
        actionRef: packageRef,
        headerTitle: '租户套餐',
        columns: packageColumns,
        search: false,
        pagination: false,
        request: async () => {
          const data = await loadPackages();
          return { data, success: true, total: data.length };
        },
        toolBarRender: () => [
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              setPackageEditing(null);
              setPackageOpen(true);
            }}
          >
            新建套餐
          </Button>,
        ],
      }}
    >
      <ProTable<Tenant>
        rowKey="id"
        style={{ marginTop: 16 }}
        headerTitle="租户"
        actionRef={tenantRef}
        columns={tenantColumns}
        search={false}
        pagination={false}
        request={async () => {
          const data = await apiRequest<Tenant[]>('/tenants');
          return { data, success: true, total: data.length };
        }}
        toolBarRender={() => [
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => setCreateOpen(true)}
          >
            开通租户
          </Button>,
        ]}
      />

      <ModalForm<PackageFormValues>
        key={packageEditing?.id ?? 'package-create'}
        title={packageEditing ? '编辑套餐' : '新建套餐'}
        open={packageOpen}
        onOpenChange={setPackageOpen}
        modalProps={{ destroyOnHidden: true, className: 'app-form-modal' }}
        initialValues={
          packageEditing
            ? {
                name: packageEditing.name,
                code: packageEditing.code,
                limits_json: packageEditing.limits_json,
                status: packageEditing.status,
              }
            : { limits_json: '{}', status: 'enabled' }
        }
        onFinish={async (values) => {
          try {
            await apiRequest<void>(
              packageEditing ? `/tenant-packages/${packageEditing.id}` : '/tenant-packages',
              { method: packageEditing ? 'PUT' : 'POST', body: values },
            );
            message.success(packageEditing ? '套餐已更新' : '套餐已创建');
            packageRef.current?.reload();
            await loadPackages();
            return true;
          } catch (error) {
            message.error(messageOf(error));
            return false;
          }
        }}
      >
        <ProFormText
          name="name"
          label="套餐名称"
          rules={[{ required: true, message: '请输入套餐名称' }]}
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
        <ProFormTextArea
          name="limits_json"
          label="配额 JSON"
          placeholder='{"max_users":100}'
          rules={[
            {
              validator: async (_rule: unknown, value?: string) => {
                const text = (value ?? '').trim();
                if (!text) return;
                try {
                  JSON.parse(text);
                } catch {
                  throw new Error('必须是合法的 JSON');
                }
              },
            },
          ]}
        />
        <ProFormSelect name="status" label="状态" options={STATUS_OPTIONS} />
      </ModalForm>

      <ModalForm<TenantFormValues>
        key={tenantEditing?.id ?? 'tenant-edit'}
        title="编辑租户"
        open={Boolean(tenantEditing)}
        onOpenChange={(open) => {
          if (!open) setTenantEditing(null);
        }}
        modalProps={{ destroyOnHidden: true, className: 'app-form-modal' }}
        dateFormatter={(value) => value.toISOString()}
        initialValues={
          tenantEditing
            ? {
                name: tenantEditing.name,
                package_id: tenantEditing.package_id ?? undefined,
                status: tenantEditing.status,
                expires_at: toDayjs(tenantEditing.expires_at),
              }
            : undefined
        }
        onFinish={async (values) => {
          if (!tenantEditing) return false;
          try {
            await apiRequest<void>(`/tenants/${tenantEditing.id}`, {
              method: 'PUT',
              body: values,
            });
            message.success('租户资料已更新');
            tenantRef.current?.reload();
            return true;
          } catch (error) {
            message.error(messageOf(error));
            return false;
          }
        }}
      >
        <ProFormText
          name="name"
          label="租户名称"
          rules={[{ required: true, message: '请输入租户名称' }]}
        />
        <ProFormSelect
          name="package_id"
          label="套餐"
          allowClear
          options={packages.map((item) => ({
            value: item.id,
            label: `${item.name} (${item.code})`,
          }))}
        />
        <ProFormSelect name="status" label="状态" options={STATUS_OPTIONS} />
        <ProFormDateTimePicker
          name="expires_at"
          label="到期时间"
          fieldProps={{ showTime: true }}
        />
      </ModalForm>

      <ModalForm<CreateTenantFormValues>
        title="开通租户"
        open={createOpen}
        onOpenChange={setCreateOpen}
        modalProps={{ destroyOnHidden: true, className: 'app-form-modal' }}
        initialValues={{ org_name: '总部' }}
        onFinish={async (values) => {
          try {
            const result = await apiRequest<{ id: number; code: string; admin_username: string }>(
              '/tenants',
              { method: 'POST', body: values },
            );
            message.success(`租户 ${result.code} 已开通，管理员 ${result.admin_username}`);
            tenantRef.current?.reload();
            return true;
          } catch (error) {
            message.error(messageOf(error));
            return false;
          }
        }}
      >
        <ProFormText
          name="name"
          label="租户名称"
          rules={[{ required: true, message: '请输入租户名称' }]}
        />
        <ProFormText
          name="code"
          label="租户编码"
          placeholder="小写字母开头，登录时使用"
          rules={[
            { required: true, message: '请输入租户编码' },
            { pattern: CODE_RULE, message: '小写字母开头，可含小写字母、数字、: . _ -' },
          ]}
        />
        <ProFormSelect
          name="package_id"
          label="套餐"
          allowClear
          options={packages.map((item) => ({
            value: item.id,
            label: `${item.name} (${item.code})`,
          }))}
        />
        <ProFormText name="org_name" label="默认组织" placeholder="默认总部" />
        <ProFormText
          name="admin_username"
          label="管理员账号"
          rules={[
            { required: true, message: '请输入管理员账号' },
            { pattern: USERNAME_RULE, message: '3-64 位字母、数字、下划线、点或短横线' },
          ]}
        />
        <ProFormText.Password
          name="admin_password"
          label="初始密码"
          rules={[{ required: true, min: 12, message: '初始密码至少 12 位' }]}
        />
        <ProFormText name="admin_nickname" label="管理员昵称" />
      </ModalForm>
    </TablePage>
  );
}

export default function TenantPage() {
  const { initialState } = useModel('@@initialState');
  const profile = (initialState as InitialState | undefined)?.profile;

  if (!isSuper(profile)) {
    return (
      <Result status="403" title="403" subTitle="仅平台超级管理员可以管理租户与套餐" />
    );
  }

  return <TenantSections />;
}
