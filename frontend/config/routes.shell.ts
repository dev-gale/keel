export const dashboardRoutes = [
  { path: '/dashboard', name: '工作台', icon: 'smile', component: './Welcome' },
  { path: '/welcome', redirect: '/dashboard' },
];

export const fallbackRoutes = [
  { path: '/', redirect: '/dashboard' },
  { path: '/403', component: './exception/403', layout: false as const },
  { path: '*', component: './exception/404', layout: false as const },
];
