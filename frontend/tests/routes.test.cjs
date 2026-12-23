const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { dirname, resolve } = require('node:path');
const { test } = require('node:test');
const { compileFunction } = require('node:vm');
const ts = require('typescript');

// Load the production route/access modules without starting Umi or a backend.
function loadTS(file, mocks = {}) {
  const { outputText } = ts.transpileModule(readFileSync(file, 'utf8'), {
    compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS },
  });
  const exports = {};
  compileFunction(outputText, ['exports', 'require'], { filename: file })(exports, (name) => {
    if (Object.hasOwn(mocks, name)) return mocks[name];
    assert.ok(name.startsWith('./') || name.startsWith('../'));
    return loadTS(resolve(dirname(file), `${name}.ts`));
  });
  return exports;
}

const { default: routes } = loadTS(resolve(__dirname, '../config/routes.ts'));
const { default: access } = loadTS(resolve(__dirname, '../src/access.ts'));

test('keeps login/MFA layout, dashboard routes and final fallback order', () => {
  assert.deepEqual(routes.slice(0, 3), [
    {
      path: '/user',
      layout: false,
      routes: [
        { name: '登录', path: '/user/login', component: './user/login' },
        { name: '双因素验证', path: '/user/login/mfa', component: './user/login/mfa' },
      ],
    },
    { path: '/dashboard', name: '工作台', icon: 'smile', component: './Welcome' },
    { path: '/welcome', redirect: '/dashboard' },
  ]);
  assert.deepEqual(routes.slice(-3), [
    { path: '/', redirect: '/dashboard' },
    { path: '/403', component: './exception/403', layout: false },
    { path: '*', component: './exception/404', layout: false },
  ]);
  assert.equal(new Set(routes.map(({ path }) => path)).size, routes.length);
});

test('keeps the legacy log redirects and all business pages hidden and guarded', () => {
  const logIndex = routes.findIndex(({ path }) => path === '/system/logs');
  assert.notEqual(logIndex, -1);
  assert.deepEqual(routes.slice(logIndex + 1, logIndex + 4), [
    { path: '/system/logs/operations', redirect: '/system/logs' },
    { path: '/system/logs/logins', redirect: '/system/logs' },
    { path: '/system/logs/requests', redirect: '/system/logs' },
  ]);
  for (const route of routes.slice(3, -3).filter(({ component }) => component)) {
    assert.equal(route.access, 'canPath', route.path);
    assert.equal(route.hideInMenu, true, route.path);
  }
  assert.deepEqual(routes.find(({ path }) => path === '/account/security'), {
    path: '/account/security',
    component: './account/security',
    name: '账户安全',
    access: 'canPath',
    hideInMenu: true,
  });
});

test('authorizes an ordinary account from its nested menu paths, without an admin bypass', () => {
  const profile = {
    user: { id: 41, username: 'operator', nickname: '', email: '', phone: '', avatar: '', status: 'enabled' },
    roles: ['operator'],
    permissions: ['system:user:read'],
    menus: [{
      id: 1, type: 'directory', code: 'system', name: '系统管理', path: '', component: '', icon: '', sort: 0,
      children: [{
        id: 2, type: 'menu', code: 'system_user', name: '用户管理', path: '/system/users',
        component: 'System/User', icon: 'UserOutlined', sort: 0,
      }, {
        id: 3, type: 'directory', code: 'system_audit', name: '审计管理', path: '', component: '', icon: '', sort: 1,
        children: [{
          id: 4, type: 'directory', code: 'system_audit_login', name: '登录审计', path: '', component: '', icon: '', sort: 0,
          children: [{
            id: 5, type: 'menu', code: 'system_audit_login_log', name: '登录日志', path: '/system/logs',
            component: 'System/Log', icon: '', sort: 0,
          }],
        }],
      }],
    }],
  };
  const guard = access({ profile });
  assert.equal(guard.canAdmin, false);
  assert.equal(guard.canPath(routes.find(({ path }) => path === '/system/users')), true);
  assert.equal(guard.canPath(routes.find(({ path }) => path === '/system/logs')), true);
  assert.equal(guard.canPath(routes.find(({ path }) => path === '/system/roles')), false);
  assert.equal(guard.canPath({ path: '/account/security' }), true);
  assert.equal(guard.hasPermission('system:user:read'), true);
  assert.equal(guard.hasPermission('system:user:delete'), false);
  assert.equal(access(undefined).canPath({ path: '/system/users' }), false);
  assert.equal(access({ profile: { ...profile, permissions: ['*'] } }).canPath({ path: '/system/roles' }), true);
});

test('ordinary password sign-in sends only account credentials and optional captcha', async () => {
  const calls = [];
  const savedTokens = [];
  const result = { access_token: 'test-token', profile: { roles: ['operator'] } };
  const { loginRequest } = loadTS(resolve(__dirname, '../src/services/auth.ts'), {
    './request': {
      apiRequest: async (path, options) => {
        calls.push([path, { ...options, body: JSON.parse(JSON.stringify(options.body)) }]);
        return result;
      },
      setAccessToken: (token) => savedTokens.push(token),
    },
  });

  assert.equal(await loginRequest('operator', 'test-password'), result);
  assert.equal(await loginRequest('operator', 'test-password', 'captcha-id', '1234'), result);
  assert.deepEqual(calls, [
    ['/auth/login', {
      method: 'POST', skipAuth: true, skipRefresh: true,
      body: { username: 'operator', password: 'test-password' },
    }],
    ['/auth/login', {
      method: 'POST', skipAuth: true, skipRefresh: true,
      body: { username: 'operator', password: 'test-password', captcha_id: 'captcha-id', captcha_code: '1234' },
    }],
  ]);
  assert.deepEqual(savedTokens, ['test-token', 'test-token']);
});
