import { LockOutlined, SafetyCertificateOutlined, UserOutlined } from '@ant-design/icons';
import { LoginForm, ProFormText } from '@ant-design/pro-components';
import { Helmet, history, useModel } from '@umijs/max';
import { Alert, App, Button, Divider } from 'antd';
import { createStyles } from 'antd-style';
import { useEffect, useState } from 'react';
import { Footer } from '@/components';
import type { InitialState } from '@/services/access';
import { firstMenuPath } from '@/services/menu';
import { getCaptcha, getOIDCProviders, loginRequest } from '@/services/request';
import type { LoginCaptcha, LoginOIDCProvider } from '@/services/types';
import { stashRedirect, takeRedirect } from '@/utils/redirect';

const useStyles = createStyles(({ token }) => ({
  container: {
    display: 'flex',
    flexDirection: 'column',
    height: '100vh',
    overflow: 'auto',
    backgroundImage: "url('/images/login-bg.webp')",
    backgroundSize: '100% 100%',
  } as const,
  content: { flex: '1', padding: '32px 0' } as const,
  oidcButton: {
    width: '100%',
    marginBottom: token.marginXS,
  } as const,
}));

export default function LoginPage() {
  const { initialState, setInitialState } = useModel('@@initialState');
  const state = initialState as InitialState | undefined;
  const { message } = App.useApp();
  const { styles } = useStyles();
  const [captcha, setCaptcha] = useState<LoginCaptcha>({ enabled: false });
  const [providers, setProviders] = useState<LoginOIDCProvider[]>([]);
  const [error, setError] = useState('');

  const loadCaptcha = async () => {
    try {
      setCaptcha(await getCaptcha());
    } catch {
      setCaptcha({ enabled: false });
    }
  };

  // biome-ignore lint/correctness/useExhaustiveDependencies: run once on mount
  useEffect(() => {
    void loadCaptcha();
    void getOIDCProviders()
      .then(setProviders)
      .catch(() => setProviders([]));
  }, []);

  // 登录成功后先提交 profile，待 initialState 就绪再由本 effect 跳转，
  // 避免 router 渲染守卫时仍用旧 state 求值导致 403
  useEffect(() => {
    if (state?.profile && history.location.pathname === '/user/login') {
      history.replace(takeRedirect() ?? firstMenuPath(state.profile.menus) ?? '/dashboard');
    }
  }, [state?.profile]);

  return (
    <div className={styles.container}>
      <Helmet>
        <title>登录 - Keel</title>
      </Helmet>
      <div className={styles.content}>
        <LoginForm
          logo={<img alt="logo" src="/logo.svg" />}
          title="Keel"
          subTitle="企业级后台管理系统"
          onFinish={async (values) => {
            setError('');
            try {
              const result = await loginRequest(
                undefined,
                String(values.username).trim(),
                String(values.password),
                captcha.captcha_id,
                values.captcha_code ? String(values.captcha_code) : undefined,
              );
              if (result.mfa_required) {
                sessionStorage.setItem(
                  'mfa_challenge',
                  JSON.stringify({
                    type: result.mfa_challenge_type,
                    token: result.mfa_challenge_token,
                  }),
                );
                stashRedirect(history.location.search);
                message.info('需要完成双因素验证');
                history.replace('/user/login/mfa');
                return false;
              }
              if (!result.profile) {
                setError('服务端未返回用户信息');
                return false;
              }
              setInitialState({ ...(state ?? {}), profile: result.profile });
              message.success('登录成功');
              return true;
            } catch (err) {
              const text = err instanceof Error ? err.message : '登录失败';
              setError(text);
              if (captcha.enabled) void loadCaptcha();
              return false;
            }
          }}
        >
          {error ? <Alert style={{ marginBottom: 24 }} title={error} type="error" showIcon /> : null}
          <ProFormText
            name="username"
            fieldProps={{ size: 'large', prefix: <UserOutlined />, autoComplete: 'username' }}
            placeholder="管理员账号"
            rules={[{ required: true, message: '请输入账号' }]}
          />
          <ProFormText.Password
            name="password"
            fieldProps={{ size: 'large', prefix: <LockOutlined />, autoComplete: 'current-password' }}
            placeholder="请输入密码"
            rules={[{ required: true, message: '请输入密码' }]}
          />
          {captcha.enabled ? (
            <div style={{ display: 'flex', gap: 12 }}>
              <ProFormText
                name="captcha_code"
                fieldProps={{ size: 'large', prefix: <SafetyCertificateOutlined /> }}
                placeholder="请输入验证码"
                rules={[{ required: true, message: '请输入验证码' }]}
              />
              <button
                type="button"
                onClick={() => void loadCaptcha()}
                style={{ border: 0, padding: 0, background: 'transparent', cursor: 'pointer', height: 40 }}
                aria-label="刷新验证码"
              >
                {captcha.image ? <img src={captcha.image} alt="验证码" style={{ height: 40 }} /> : null}
              </button>
            </div>
          ) : null}
          {providers.length > 0 ? (
            <>
              <Divider plain>或使用企业身份登录</Divider>
              {providers.map((provider) => (
                <Button
                  key={provider.name}
                  className={styles.oidcButton}
                  onClick={() => window.location.assign(provider.login_url)}
                >
                  {provider.display_name}
                </Button>
              ))}
            </>
          ) : null}
        </LoginForm>
      </div>
      <Footer />
    </div>
  );
}
