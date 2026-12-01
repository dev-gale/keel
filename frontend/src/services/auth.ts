import { apiRequest, clearClientSession, setAccessToken } from './request';
import type { LoginResult } from './types';

export interface LoginCaptcha {
  enabled: boolean;
  captcha_id?: string;
  image?: string;
}

export interface LoginOIDCProvider {
  name: string;
  display_name: string;
  login_url: string;
}

const anonymous = { skipAuth: true, skipRefresh: true };

export async function loginRequest(
  username: string,
  password: string,
  captchaID?: string,
  captchaCode?: string,
): Promise<LoginResult> {
  const result = await apiRequest<LoginResult>('/auth/login', {
    ...anonymous,
    method: 'POST',
    body: { username, password, captcha_id: captchaID, captcha_code: captchaCode },
  });
  if (result.access_token) setAccessToken(result.access_token);
  return result;
}

export async function logoutRequest(): Promise<void> {
  try {
    await apiRequest('/auth/logout', { method: 'POST' });
  } finally {
    clearClientSession();
  }
}

export const getCaptcha = () => apiRequest<LoginCaptcha>('/auth/captcha', anonymous);
export const getOIDCProviders = () => apiRequest<LoginOIDCProvider[]>('/auth/oidc/providers', anonymous);

export interface MFASetup {
  secret: string;
  otpauth_url: string;
}

export const setupLoginMFA = (challengeToken: string) =>
  apiRequest<MFASetup>('/auth/mfa/enroll/setup', {
    ...anonymous,
    method: 'POST',
    body: { challenge_token: challengeToken },
  });

export const verifyLoginMFA = (challengeToken: string | undefined, code: string, useRecovery: boolean) =>
  apiRequest<LoginResult>(useRecovery ? '/auth/mfa/recovery' : '/auth/mfa/verify', {
    ...anonymous,
    method: 'POST',
    body: { code, challenge_token: challengeToken },
  });

export const confirmLoginMFA = (challengeToken: string | undefined, code: string) =>
  apiRequest<LoginResult>('/auth/mfa/enroll/confirm', {
    ...anonymous,
    method: 'POST',
    body: { challenge_token: challengeToken, code },
  });

export interface AuthSession {
  id: number;
  device_name: string;
  ip: string;
  user_agent: string;
  last_seen_at: string;
  expires_at: string;
  current: boolean;
  revoked_at?: string | null;
}

export interface SecurityInfo {
  mfa_enabled: boolean;
  mfa_required: boolean;
  factor?: { type: string; confirmed_at?: string; last_used_at?: string };
  recovery_codes_remaining: number;
  identities: { provider: string; email: string; created_at: string }[];
}

export const getSecurityInfo = () => apiRequest<SecurityInfo>('/auth/security');
export const listSessions = () => apiRequest<AuthSession[]>('/auth/sessions');
export const revokeSession = (id: number) => apiRequest(`/auth/sessions/${id}`, { method: 'DELETE' });
export const setupAccountMFA = () => apiRequest<MFASetup>('/auth/account/mfa/setup', { method: 'POST' });
export const disableAccountMFA = (password: string) =>
  apiRequest('/auth/account/mfa', { method: 'DELETE', body: { password } });
export const confirmAccountMFA = (code: string) =>
  apiRequest<{ recovery_codes?: string[]; re_login_required?: boolean }>('/auth/account/mfa/confirm', {
    method: 'POST',
    body: { code },
  });
export const unlinkOIDC = (provider: string) => apiRequest(`/auth/oidc/${provider}/link`, { method: 'DELETE' });
export const changePassword = (oldPassword: string, newPassword: string) =>
  apiRequest('/auth/password', { method: 'PUT', body: { old_password: oldPassword, new_password: newPassword } });
