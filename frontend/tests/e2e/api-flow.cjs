#!/usr/bin/env node
/**
 * 后端 API 冒烟：不依赖浏览器，直接校验认证与各模块读取接口。
 *
 * 用法：E2E_BASE_URL=http://127.0.0.1:8080 npm run e2e:api
 */
const { loadPayloadTransport } = require('./payload-client.cjs');
const BASE = process.env.E2E_BASE_URL || 'http://127.0.0.1:8080';
const USERNAME = process.env.E2E_USERNAME || 'admin';
const PASSWORD = process.env.E2E_PASSWORD || '';
const TENANT = process.env.E2E_TENANT || 'default';
const REFRESH_COOKIE = process.env.E2E_REFRESH_COOKIE || 'keel_refresh';

const results = [];
function check(name, ok, detail) {
  results.push({ name, ok });
  console.log(`${ok ? 'PASS' : 'FAIL'} ${name}${detail ? ` (${detail})` : ''}`);
}

async function main() {
  const createPayloadTransport = await loadPayloadTransport();
  const send = createPayloadTransport(`${BASE}/api/v1`);
  async function call(path, options) {
    const response = await send(path, options);
    const payload = await response.json();
    return { status: response.status, payload, cookies: response.headers.getSetCookie?.() ?? [] };
  }

  const login = await call('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ tenant_code: TENANT, username: USERNAME, password: PASSWORD }),
  });
  check('POST /auth/login', login.status === 200, String(login.status));
  const token = login.payload?.data?.access_token;
  check('返回 access_token', Boolean(token));

  const auth = { Authorization: `Bearer ${token}` };
  const refreshCookie = login.cookies.find((cookie) => cookie.startsWith(`${REFRESH_COOKIE}=`));
  check('登录写入 HttpOnly Cookie', /;\s*httponly\b/i.test(refreshCookie ?? ''));
  const endpoints = [
    '/auth/me',
    '/users?page_size=5',
    '/roles?page_size=5',
    '/menus',
    '/apis?page_size=5',
    '/orgs',
    '/positions?page_size=5',
    '/tenant-packages',
    '/tenants',
    '/dict-types?page_size=5',
    '/files?page_size=5',
    '/jobs?page_size=5',
    '/logs?page_size=5',
    '/logs?type=operation&page_size=5',
    '/auth/sessions',
    '/auth/security',
  ];
  for (const path of endpoints) {
    const result = await call(path, { headers: auth });
    check(`GET ${path}`, result.status === 200, String(result.status));
  }

  const anonymous = await call('/users');
  check('未认证访问返回 401', anonymous.status === 401, String(anonymous.status));

  const refresh = await call('/auth/refresh', {
    method: 'POST',
    headers: { Cookie: refreshCookie?.split(';', 1)[0] ?? '', Origin: new URL(BASE).origin },
  });
  check('POST /auth/refresh', refresh.status === 200 && Boolean(refresh.payload?.data?.access_token), String(refresh.status));

  const logout = await call('/auth/logout', {
    method: 'POST',
    headers: { Authorization: `Bearer ${refresh.payload?.data?.access_token ?? token}` },
  });
  check('POST /auth/logout', logout.status === 200, String(logout.status));

  const failed = results.filter((item) => !item.ok).length;
  console.log(`\n结果：${results.length - failed}/${results.length} 通过`);
  process.exit(failed === 0 ? 0 : 1);
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
