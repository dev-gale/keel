/**
 * @name 代理的配置
 * @description 本地开发把 /api、/llms.txt 与 /mcp 代理到 Go 后端
 * @doc https://umijs.org/docs/guides/proxy
 */
const backend = {
  '/api/': {
    target: 'http://127.0.0.1:8080',
    changeOrigin: false,
  },
  '/llms.txt': {
    target: 'http://127.0.0.1:8080',
    changeOrigin: false,
  },
  '/mcp': {
    target: 'http://127.0.0.1:8080',
    changeOrigin: false,
  },
};

export default {
  dev: { ...backend },
  test: { ...backend },
  pre: { ...backend },
};
