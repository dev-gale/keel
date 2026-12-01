import { protectedRoute } from './protectedRoute';

export const infrastructureRoutes = [
  protectedRoute('/infrastructure/dictionaries', '字典管理', './infrastructure/dictionary'),
  protectedRoute('/infrastructure/files', '文件管理', './infrastructure/file'),
  protectedRoute('/infrastructure/jobs', '定时任务', './infrastructure/job'),
];
