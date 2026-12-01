import { accountRoutes, loginRoutes } from './routes.account';
import { aiRoutes } from './routes.ai';
import { infrastructureRoutes } from './routes.infrastructure';
import { dashboardRoutes, fallbackRoutes } from './routes.shell';
import { systemRoutes } from './routes.system';

export default [
  ...loginRoutes,
  ...dashboardRoutes,
  ...systemRoutes,
  ...infrastructureRoutes,
  ...aiRoutes,
  ...accountRoutes,
  ...fallbackRoutes,
];
