import { LockOutlined, LogoutOutlined, SafetyCertificateOutlined } from '@ant-design/icons';
import { ProFormText } from '@ant-design/pro-components';
import { history, useModel } from '@umijs/max';
import { App, Dropdown } from 'antd';
import type React from 'react';
import { useState } from 'react';
import EntityModalForm from '@/components/EntityModalForm';
import type { InitialState } from '@/services/access';
import { apiRequest, clearClientSession, logoutRequest } from '@/services/request';
import { PASSWORD_RULES } from '@/constants/password';

interface PasswordFormValues {
  old_password: string;
  new_password: string;
  confirm_password: string;
}

export default function AvatarDropdown({ children }: { children: React.ReactNode }) {
  const { initialState, setInitialState } = useModel('@@initialState');
  const state = initialState as InitialState | undefined;
  const { message } = App.useApp();
  const [passwordOpen, setPasswordOpen] = useState(false);

  const handleLogout = async () => {
    try {
      await logoutRequest();
      message.success('已安全退出');
    } catch {
      /* 忽略，服务端会话由 Refresh 过期或撤销兜底 */
    } finally {
      setInitialState((s) => ({ ...(s as InitialState), profile: undefined }));
      history.replace('/user/login');
    }
  };

  return (
    <>
      <Dropdown
        menu={{
          items: [
            {
              key: 'identity',
              label: `${state?.profile?.user.nickname || ''} · ${state?.profile?.roles.join(', ') || ''}`,
              disabled: true,
            },
            { type: 'divider' },
            { key: 'security', icon: <SafetyCertificateOutlined />, label: '账户安全' },
            { key: 'password', icon: <LockOutlined />, label: '修改密码' },
            { type: 'divider' },
            { key: 'logout', icon: <LogoutOutlined />, label: '退出登录', danger: true },
          ],
          onClick: ({ key }) => {
            if (key === 'logout') void handleLogout();
            if (key === 'security') history.push('/account/security');
            if (key === 'password') setPasswordOpen(true);
          },
        }}
      >
        {children}
      </Dropdown>

      <EntityModalForm<PasswordFormValues>
        title="修改登录密码"
        open={passwordOpen}
        onCancel={() => setPasswordOpen(false)}
        labelCol={['当前密码', '新密码', '确认新密码']}
        onFinish={async (values) => {
          try {
            await apiRequest('/auth/password', {
              method: 'PUT',
              body: { old_password: values.old_password, new_password: values.new_password },
            });
            message.success('密码已更新，请重新登录');
            setPasswordOpen(false);
            clearClientSession();
            setInitialState((s) => ({ ...(s as InitialState), profile: undefined }));
            history.replace('/user/login');
          } catch (error) {
            message.error(error instanceof Error ? error.message : '修改密码失败');
          }
        }}
      >
        <ProFormText.Password
          name="old_password"
          label="当前密码"
          fieldProps={{ prefix: <LockOutlined />, autoComplete: 'current-password' }}
          rules={[{ required: true, message: '请输入当前密码' }]}
        />
        <ProFormText.Password
          name="new_password"
          label="新密码"
          fieldProps={{ prefix: <LockOutlined />, autoComplete: 'new-password' }}
          rules={PASSWORD_RULES}
        />
        <ProFormText.Password
          name="confirm_password"
          label="确认新密码"
          fieldProps={{ prefix: <LockOutlined />, autoComplete: 'new-password' }}
          dependencies={['new_password']}
          rules={[
            { required: true, message: '请再次输入新密码' },
            ({ getFieldValue }) => ({
              validator(_, value) {
                if (!value || getFieldValue('new_password') === value) return Promise.resolve();
                return Promise.reject(new Error('两次输入的密码不一致'));
              },
            }),
          ]}
        />
      </EntityModalForm>
    </>
  );
}
