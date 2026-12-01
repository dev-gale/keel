import { protectedRoute } from './protectedRoute';

export const aiRoutes = [
  protectedRoute('/ai/llms-txt', 'LLMs.txt', './ai/llms-txt'),
  protectedRoute('/ai/skills', 'Agent Skills', './ai/skills'),
  protectedRoute('/ai/mcp', 'MCP Server', './ai/mcp'),
];
