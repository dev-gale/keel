/**
 * @name 代理的配置
 * @description 本地开发把 /api、/llms.txt 与 /mcp 代理到 Go 后端
 * @doc https://umijs.org/docs/guides/proxy
 */
export const target = process.env.KEEL_DEV_API_URL || 'http://127.0.0.1:8080';

const backend = {
  '/api/': {
    target,
    changeOrigin: false,
  },
  '/llms.txt': {
    target,
    changeOrigin: false,
  },
  '/mcp': {
    target,
    changeOrigin: false,
  },
};

export default {
  dev: { ...backend },
  test: { ...backend },
  pre: { ...backend },
};
