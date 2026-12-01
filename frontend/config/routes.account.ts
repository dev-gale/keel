import { protectedRoute } from './protectedRoute';

export const loginRoutes = [
  {
    path: '/user',
    layout: false as const,
    routes: [
      { name: '登录', path: '/user/login', component: './user/login' },
      { name: '双因素验证', path: '/user/login/mfa', component: './user/login/mfa' },
    ],
  },
];

export const accountRoutes = [
  protectedRoute('/account/security', '账户安全', './account/security'),
];
