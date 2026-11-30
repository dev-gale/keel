import { history } from '@umijs/max';

const loginPath = '/user/login';
const stashKey = 'login_redirect';

interface LocationLike {
  pathname: string;
  search?: string;
  hash?: string;
}

export function buildLoginUrl(current: LocationLike): string {
  const target = `${current.pathname}${current.search ?? ''}${current.hash ?? ''}`;
  return `${loginPath}?redirect=${encodeURIComponent(target)}`;
}

export function safeRedirect(raw: string | null | undefined): string | undefined {
  if (!raw) return undefined;
  if (!raw.startsWith('/') || raw.startsWith('//') || raw.includes('\\')) return undefined;
  if (raw.split(/[?#]/)[0] === loginPath) return undefined;
  return raw;
}

export function stashRedirect(search: string): void {
  const target = safeRedirect(new URLSearchParams(search).get('redirect'));
  if (target) sessionStorage.setItem(stashKey, target);
}

export function takeRedirect(): string | undefined {
  const stashed = sessionStorage.getItem(stashKey);
  sessionStorage.removeItem(stashKey);
  return safeRedirect(stashed ?? new URLSearchParams(history.location.search).get('redirect'));
}
