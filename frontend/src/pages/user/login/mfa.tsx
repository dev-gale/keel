import { KeyOutlined, SafetyCertificateOutlined } from '@ant-design/icons';
import type { ProFormInstance } from '@ant-design/pro-components';
import { LoginForm, ProFormText } from '@ant-design/pro-components';
import { Helmet, history, useModel } from '@umijs/max';
import { Alert, App, Button, QRCode, Spin, Typography } from 'antd';
import { createStyles } from 'antd-style';
import { useEffect, useRef, useState } from 'react';
import { Footer } from '@/components';
import RecoveryCodesModal from '@/components/RecoveryCodesModal';
import type { InitialState } from '@/services/access';
import { firstMenuPath } from '@/services/menu';
import { apiRequest, setAccessToken } from '@/services/request';
import type { MFASetup } from '@/services/types';
import { takeRedirect } from '@/utils/redirect';

interface Challenge {
  type?: 'verify' | 'enroll';
  token?: string;
}

interface MFAEnrollResult {
  access_token?: string;
  profile?: InitialState['profile'];
  recovery_codes?: string[];
}

const useStyles = createStyles(() => ({
  container: {
    display: 'flex',
    flexDirection: 'column',
    height: '100vh',
    overflow: 'auto',
    backgroundImage: "url('/images/mfa-bg.webp')",
    backgroundSize: '100% 100%',
  } as const,
  content: { flex: '1', padding: '32px 0' } as const,
}));

export default function MFAPage() {
  const { initialState, setInitialState } = useModel('@@initialState');
  const state = initialState as InitialState | undefined;
  const { message } = App.useApp();
  const { styles } = useStyles();
  const [challenge, setChallenge] = useState<Challenge>({});
  const [error, setError] = useState('');
  const [useRecovery, setUseRecovery] = useState(false);
  const [setup, setSetup] = useState<MFASetup | null>(null);
  const [setupLoading, setSetupLoading] = useState(false);
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [pendingProfile, setPendingProfile] = useState<NonNullable<InitialState['profile']> | null>(null);
  const formRef = useRef<ProFormInstance<{ code?: string }> | undefined>(undefined);
  const isEnroll = challenge.type === 'enroll';

  useEffect(() => {
    const raw = sessionStorage.getItem('mfa_challenge');
    if (!raw) {
      history.replace('/user/login');
      return;
    }
    let parsed: Challenge;
    try {
      parsed = JSON.parse(raw) as Challenge;
    } catch {
      history.replace('/user/login');
      return;
    }
    setChallenge(parsed);
    if (parsed.type === 'enroll') {
      if (!parsed.token) {
        history.replace('/user/login');
        return;
      }
      setSetupLoading(true);
      apiRequest<MFASetup>('/auth/mfa/enroll/setup', {
        method: 'POST',
        skipAuth: true,
        skipRefresh: true,
        body: { challenge_token: parsed.token },
      })
        .then(setSetup)
        .catch(() => {
          message.error('绑定会话已失效，请重新登录');
          history.replace('/user/login');
        })
        .finally(() => setSetupLoading(false));
    }
  }, [message]);

  const enterSystem = (profile: NonNullable<InitialState['profile']>) => {
    sessionStorage.removeItem('mfa_challenge');
    setInitialState((s) => ({ ...(s as InitialState), profile }));
  };

  // 先提交 profile，待 initialState 就绪再跳转，避免守卫用旧 state 求值产生 403
  useEffect(() => {
    if (state?.profile && history.location.pathname === '/user/login/mfa') {
      history.replace(takeRedirect() ?? firstMenuPath(state.profile.menus) ?? '/dashboard');
    }
  }, [state?.profile]);

  const finish = async (payload: Record<string, string>) => {
    setError('');
    try {
      const path = useRecovery ? '/auth/mfa/recovery' : '/auth/mfa/verify';
      const result = await apiRequest<{ access_token?: string; profile?: InitialState['profile'] }>(path, {
        method: 'POST',
        skipAuth: true,
        skipRefresh: true,
        body: { ...payload, challenge_token: challenge.token },
      });
      if (!result.profile) {
        setError('服务端未返回用户信息');
        return false;
      }
      if (result.access_token) setAccessToken(result.access_token);
      message.success('验证通过');
      enterSystem(result.profile);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : '验证失败');
      return false;
    }
  };

  const enroll = async (code: string) => {
    setError('');
    try {
      const result = await apiRequest<MFAEnrollResult>('/auth/mfa/enroll/confirm', {
        method: 'POST',
        skipAuth: true,
        skipRefresh: true,
        body: { challenge_token: challenge.token, code },
      });
      if (!result.profile) {
        setError('服务端未返回用户信息');
        return false;
      }
      if (result.access_token) setAccessToken(result.access_token);
      if (result.recovery_codes?.length) {
        setPendingProfile(result.profile);
        setRecoveryCodes(result.recovery_codes);
      } else {
        message.success('绑定成功');
        enterSystem(result.profile);
      }
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : '绑定失败');
      return false;
    }
  };

  return (
    <div className={styles.container}>
      <Helmet>
        <title>双因素验证 - Keel</title>
      </Helmet>
      <div className={styles.content}>
        <LoginForm
          formRef={formRef}
          logo={<img alt="logo" src="/logo.svg" />}
          title="双因素验证"
          subTitle={isEnroll ? '首次登录需要绑定验证器' : '请输入验证器中的 6 位动态码'}
          onFinish={async (values) =>
            isEnroll ? enroll(String(values.code ?? '')) : finish({ code: String(values.code ?? '') })
          }
        >
          {error ? <Alert style={{ marginBottom: 24 }} title={error} type="error" showIcon /> : null}
          {isEnroll ? (
            <div style={{ textAlign: 'center', marginBottom: 24 }}>
              {setupLoading ? (
                <Spin style={{ margin: '16px 0' }} />
              ) : setup ? (
                <>
                  <QRCode value={setup.otpauth_url} />
                  <Typography.Paragraph style={{ marginTop: 12, marginBottom: 0 }}>
                    密钥：
                    <Typography.Text code copyable={{ text: setup.secret }}>
                      {setup.secret}
                    </Typography.Text>
                  </Typography.Paragraph>
                  <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
                    用验证器扫描二维码或手动输入密钥，然后输入动态码完成绑定。
                  </Typography.Paragraph>
                </>
              ) : (
                <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
                  正在生成绑定二维码…
                </Typography.Paragraph>
              )}
            </div>
          ) : null}
          <ProFormText
            name="code"
            fieldProps={{
              size: 'large',
              prefix: useRecovery && !isEnroll ? <KeyOutlined /> : <SafetyCertificateOutlined />,
              autoComplete: 'one-time-code',
            }}
            placeholder={useRecovery && !isEnroll ? '请输入恢复码' : '请输入 6 位动态码'}
            rules={[{ required: true, message: '请输入验证码' }]}
          />
          {!isEnroll ? (
            <div style={{ textAlign: 'center' }}>
              <Button
                type="link"
                size="small"
                onClick={() => {
                  setUseRecovery((value) => !value);
                  setError('');
                  formRef.current?.setFieldsValue({ code: '' });
                }}
              >
                {useRecovery ? '改用动态码验证' : '使用恢复码'}
              </Button>
            </div>
          ) : null}
        </LoginForm>
      </div>
      <RecoveryCodesModal
        codes={recoveryCodes}
        open={recoveryCodes.length > 0}
        onClose={() => {
          setRecoveryCodes([]);
          if (pendingProfile) {
            message.success('绑定成功');
            enterSystem(pendingProfile);
          }
        }}
      />
      <Footer />
    </div>
  );
}
