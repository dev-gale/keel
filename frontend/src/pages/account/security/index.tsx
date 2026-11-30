import { SafetyCertificateOutlined } from '@ant-design/icons';
import type { ProColumns } from '@ant-design/pro-components';
import { PageContainer, ProCard, ProTable } from '@ant-design/pro-components';
import { App, Button, Popconfirm, QRCode, Tag, Typography } from 'antd';
import { useEffect, useState } from 'react';
import { history, useModel } from '@umijs/max';
import { PromptModal } from '@/components/PromptModal';
import RecoveryCodesModal from '@/components/RecoveryCodesModal';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { apiRequest, clearClientSession } from '@/services/request';
import type { InitialState } from '@/services/access';
import type { AuthSession, MFASetup, SecurityInfo } from '@/services/types';

export default function SecurityPage() {
  const { message } = App.useApp();
  const { setInitialState } = useModel('@@initialState');
  const [security, setSecurity] = useState<SecurityInfo | null>(null);
  const [setup, setSetup] = useState<MFASetup | null>(null);
  const [sessions, setSessions] = useState<AuthSession[]>([]);
  const [disableOpen, setDisableOpen] = useState(false);
  const [codeOpen, setCodeOpen] = useState(false);
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [pendingRelogin, setPendingRelogin] = useState(false);
  const [securityLoading, setSecurityLoading] = useState(true);
  const [sessionsLoading, setSessionsLoading] = useState(true);
  const [binding, setBinding] = useState(false);
  const [unbindingProvider, setUnbindingProvider] = useState<string | null>(null);
  const [revokingId, setRevokingId] = useState<number | null>(null);

  const leaveForRelogin = () => {
    clearClientSession();
    setInitialState((s) => ({ ...(s as InitialState), profile: undefined }));
    history.replace('/user/login');
  };

  const loadSecurity = async () => {
    setSecurityLoading(true);
    try {
      setSecurity(await apiRequest<SecurityInfo>('/auth/security'));
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载安全信息失败');
    } finally {
      setSecurityLoading(false);
    }
  };

  const loadSessions = async () => {
    setSessionsLoading(true);
    try {
      setSessions(await apiRequest<AuthSession[]>('/auth/sessions'));
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载会话失败');
    } finally {
      setSessionsLoading(false);
    }
  };

  // biome-ignore lint/correctness/useExhaustiveDependencies: run once on mount
  useEffect(() => {
    void loadSecurity();
    void loadSessions();
  }, []);

  const columns: ProColumns<AuthSession>[] = [
    { title: '设备', dataIndex: 'device_name', width: 120 },
    { title: 'IP', dataIndex: 'ip', width: 120 },
    { title: 'User-Agent', dataIndex: 'user_agent', width: 320, ellipsis: true },
    { title: '最近活跃', dataIndex: 'last_seen_at', valueType: 'dateTime', width: 170 },
    { title: '过期时间', dataIndex: 'expires_at', valueType: 'dateTime', width: 170 },
    {
      title: '状态',
      dataIndex: 'current',
      width: 100,
      render: (_, record) =>
        record.revoked_at ? <Tag>已撤销</Tag> : record.current ? <Tag color="success">当前</Tag> : <Tag color="processing">活跃</Tag>,
    },
    {
      title: '操作',
      valueType: 'option',
      width: actionColumnWidth(['撤销']),
      render: (_, record) =>
        record.current || record.revoked_at ? null : [
          <Popconfirm
            key="revoke"
            title="确认撤销该会话？"
            onConfirm={async () => {
              setRevokingId(record.id);
              try {
                await apiRequest(`/auth/sessions/${record.id}`, { method: 'DELETE' });
                message.success('已撤销');
                void loadSessions();
              } catch (error) {
                message.error(error instanceof Error ? error.message : '撤销失败');
              } finally {
                setRevokingId(null);
              }
            }}
          >
            <Button type="link" size="small" loading={revokingId === record.id}>
              撤销
            </Button>
          </Popconfirm>,
        ],
    },
  ];

  return (
    <PageContainer title={false}>
      <ProCard title="双因素认证" headerBordered loading={securityLoading} style={{ marginBottom: 16 }}>
        <Typography.Paragraph>
          状态：
          {security?.mfa_enabled ? <Tag color="success">已启用</Tag> : <Tag>未启用</Tag>}
          {security?.mfa_required ? <Tag color="warning">管理员强制</Tag> : null}
          　恢复码剩余：{security?.recovery_codes_remaining ?? 0}
        </Typography.Paragraph>
        {!security?.mfa_enabled ? (
          <Button
            type="primary"
            icon={<SafetyCertificateOutlined />}
            loading={binding}
            onClick={async () => {
              setBinding(true);
              try {
                setSetup(await apiRequest<MFASetup>('/auth/account/mfa/setup', { method: 'POST' }));
              } catch (error) {
                message.error(error instanceof Error ? error.message : '初始化失败');
              } finally {
                setBinding(false);
              }
            }}
          >
            绑定验证器
          </Button>
        ) : (
          <Button danger onClick={() => setDisableOpen(true)}>
            停用
          </Button>
        )}
        {setup ? (
          <ProCard ghost style={{ marginTop: 16 }}>
            <QRCode value={setup.otpauth_url} />
            <Typography.Paragraph style={{ marginTop: 16 }}>
              密钥：<Typography.Text code copyable={{ text: setup.secret }}>{setup.secret}</Typography.Text>
            </Typography.Paragraph>
            <Typography.Paragraph>
              用验证器扫描二维码或手动输入密钥，然后提交 6 位动态码完成绑定。
            </Typography.Paragraph>
            <Button type="primary" onClick={() => setCodeOpen(true)}>
              提交动态码
            </Button>
          </ProCard>
        ) : null}
      </ProCard>

      <ProCard title="外部身份" headerBordered loading={securityLoading} style={{ marginBottom: 16 }}>
        {(security?.identities ?? []).length ? (
          security?.identities.map((identity) => (
            <Typography.Paragraph key={identity.provider}>
              {identity.provider} · {identity.email}
              <Popconfirm
                title="确认解绑该外部身份？"
                description={`解绑后可能无法通过 ${identity.provider} 登录`}
                onConfirm={async () => {
                  setUnbindingProvider(identity.provider);
                  try {
                    await apiRequest(`/auth/oidc/${identity.provider}/link`, { method: 'DELETE' });
                    message.success('已解绑');
                    void loadSecurity();
                  } catch (error) {
                    if (
                      error instanceof Error &&
                      ((error as Error & { code?: number }).code === 40901 ||
                        error.message === 'last_login_method')
                    ) {
                      message.error('该身份是当前唯一登录方式，请先设置本地密码');
                    } else {
                      message.error(error instanceof Error ? error.message : '解绑失败');
                    }
                  } finally {
                    setUnbindingProvider(null);
                  }
                }}
              >
                <Button type="link" size="small" danger loading={unbindingProvider === identity.provider}>
                  解绑
                </Button>
              </Popconfirm>
            </Typography.Paragraph>
          ))
        ) : (
          <Typography.Text type="secondary">未绑定外部身份</Typography.Text>
        )}
      </ProCard>

      <ProCard title="登录会话" headerBordered>
        <ProTable<AuthSession>
          rowKey="id"
          columns={columns}
          search={false}
          options={false}
          pagination={false}
          loading={sessionsLoading}
          dataSource={sessions}
          scroll={{ x: 'max-content' }}
        />
      </ProCard>
      <PromptModal
        open={disableOpen}
        title="停用双因素认证"
        placeholder="请输入当前密码"
        inputType="password"
        okText="确认停用"
        onCancel={() => setDisableOpen(false)}
        onSubmit={async (password) => {
          try {
            await apiRequest('/auth/account/mfa', { method: 'DELETE', body: { password } });
            message.success('已停用');
            void loadSecurity();
            return true;
          } catch (error) {
            message.error(error instanceof Error ? error.message : '停用失败');
            return false;
          }
        }}
      />
      <PromptModal
        open={codeOpen}
        title="完成验证器绑定"
        placeholder="请输入 6 位动态码"
        okText="提交"
        onCancel={() => setCodeOpen(false)}
        onSubmit={async (code) => {
          try {
            const result = await apiRequest<{ recovery_codes?: string[]; re_login_required?: boolean }>(
              '/auth/account/mfa/confirm',
              { method: 'POST', body: { code } },
            );
            setSetup(null);
            if (result?.re_login_required) {
              message.success('MFA 已启用，会话已更新，请重新登录');
              if (result?.recovery_codes?.length) {
                setPendingRelogin(true);
                setRecoveryCodes(result.recovery_codes);
              } else {
                leaveForRelogin();
              }
              return true;
            }
            message.success('绑定成功');
            if (result?.recovery_codes?.length) setRecoveryCodes(result.recovery_codes);
            void loadSecurity();
            return true;
          } catch (error) {
            message.error(error instanceof Error ? error.message : '验证失败');
            return false;
          }
        }}
      />
      <RecoveryCodesModal
        codes={recoveryCodes}
        open={recoveryCodes.length > 0}
        onClose={() => {
          setRecoveryCodes([]);
          if (pendingRelogin) {
            setPendingRelogin(false);
            leaveForRelogin();
          }
        }}
      />
    </PageContainer>
  );
}
