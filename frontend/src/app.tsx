import { UserOutlined } from '@ant-design/icons';
import type { RunTimeLayoutConfig } from '@umijs/max';
import { history, Link } from '@umijs/max';
import type React from 'react';
import { useEffect } from 'react';
import defaultSettings from '../config/defaultSettings';
import { ErrorBoundary, OfflineBanner } from '@/components';
import AvatarDropdown from '@/components/AvatarDropdown';
import type { InitialState } from '@/services/access';
import { buildMenuRoutes, renderMenuItemContent } from '@/services/menu';
import { clearClientSession, getAccessToken, refreshSession } from '@/services/request';
import { buildLoginUrl } from '@/utils/redirect';

const loginPath = '/user/login';
const mfaPath = '/user/login/mfa';

export async function getInitialState(): Promise<InitialState> {
  const profile = await refreshSession();
  return {
    profile,
    settings: defaultSettings as InitialState['settings'],
  };
}

export const layout: RunTimeLayoutConfig = ({ initialState }) => {
  const menuData = buildMenuRoutes(initialState?.profile?.menus ?? []);
  const topLevelPaths = new Set(
    menuData.map((item) => item.path).filter((path): path is string => Boolean(path)),
  );
  return {
    menuItemRender: (item, dom, menuProps) => {
      const content = renderMenuItemContent(item, dom, menuProps, topLevelPaths);
      return item.path ? (
        <Link to={item.path} prefetch>
          {content}
        </Link>
      ) : (
        content
      );
    },
    avatarProps: {
      src: initialState?.profile?.user.avatar || undefined,
      icon: <UserOutlined />,
      fallback: '/images/avatar-default.svg',
      title: initialState?.profile?.user.nickname || '未登录',
      render: (_, avatarChildren) => <AvatarDropdown>{avatarChildren}</AvatarDropdown>,
    },
    onPageChange: () => {
      const current = history.location;
      const onLoginPage = current.pathname === loginPath || current.pathname === mfaPath;
      if (initialState?.profile || getAccessToken() || onLoginPage) return;
      history.replace(buildLoginUrl(current));
    },
    bgLayoutImgList: [
      {
        src: '/images/bg-layout-1.webp',
        left: 85,
        bottom: 100,
        height: '303px',
      },
      {
        src: '/images/bg-layout-2.webp',
        bottom: -68,
        right: -45,
        height: '303px',
      },
      {
        src: '/images/bg-layout-3.webp',
        bottom: 0,
        left: 0,
        width: '331px',
      },
    ],
    ErrorBoundary,
    menuDataRender: () => menuData,
    menu: { autoClose: false },
    childrenRender: (children) => <>{children}</>,
    ...initialState?.settings,
  };
};

export function rootContainer(container: React.ReactNode) {
  return (
    <>
      <OfflineBanner />
      <ErrorBoundary>
        <SessionExpiryWatcher />
        {container}
      </ErrorBoundary>
    </>
  );
}

function SessionExpiryWatcher() {
  useEffect(() => {
    const handleExpired = () => {
      clearClientSession();
      if (!window.location.pathname.startsWith(loginPath)) {
        history.replace(buildLoginUrl(window.location));
      }
    };
    window.addEventListener('auth:expired', handleExpired);
    return () => window.removeEventListener('auth:expired', handleExpired);
  }, []);
  return null;
}
