#!/usr/bin/env node
/**
 * 端到端冒烟：真实浏览器走「登录 → 动态菜单 → 核心页面 → 官方视觉」。
 *
 * 用法：先启动后端 (8080) 与前端 dev server (8000)，再执行 npm run e2e。
 */
const { chromium } = require('playwright');

const BASE = process.env.E2E_BASE_URL || 'http://127.0.0.1:8000';
const USERNAME = process.env.E2E_USERNAME || 'admin';
const PASSWORD = process.env.E2E_PASSWORD || '';

const results = [];
function check(name, ok, detail) {
  results.push({ name, ok, detail });
  console.log(`${ok ? 'PASS' : 'FAIL'} ${name}${detail ? ` (${detail})` : ''}`);
}

async function main() {
  const browser = await chromium.launch({ channel: process.env.E2E_CHANNEL || undefined });
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  const pageErrors = [];
  page.on('pageerror', (error) => pageErrors.push(error.message));

  try {
    await page.goto(`${BASE}/system/roles`, { waitUntil: 'domcontentloaded' });
    await page.waitForURL(
      (url) => url.pathname === '/user/login' && url.searchParams.get('redirect') === '/system/roles',
      { timeout: 20000 },
    );
    check('未登录访问受保护页跳登录并携带 redirect', true, page.url());
    await page.getByText('企业级后台管理系统').waitFor({ state: 'visible', timeout: 20000 });
    check('登录页渲染', true);
    check('登录页提供账号和密码输入', await page.getByPlaceholder('管理员账号').isVisible() &&
      await page.getByPlaceholder('请输入密码').isVisible());

    const fontFamily = await page.evaluate(() => getComputedStyle(document.body).fontFamily);
    check('官方字体生效', /AlibabaSans/i.test(fontFamily), fontFamily.slice(0, 60));

    await page.getByPlaceholder('管理员账号').fill(USERNAME);
    await page.getByPlaceholder('请输入密码').fill(PASSWORD);
    const [loginResponse] = await Promise.all([
      page.waitForResponse((response) => new URL(response.url()).pathname === '/api/v1/auth/login'),
      page.getByRole('button', { name: /登/ }).first().click(),
    ]);
    const loginRequest = loginResponse.request();
    check('登录请求走密文传输', loginRequest.headers()['x-payload']?.startsWith('v1.') &&
      loginRequest.headers()['content-type'] === 'application/octet-stream');
    check('登录响应走密文传输', loginResponse.headers()['x-payload'] === 'v1' &&
      loginResponse.headers()['content-type'] === 'application/octet-stream');
    await page.waitForURL((url) => url.pathname === '/system/roles', { timeout: 25000 });
    check('登录成功后跳转', new URL(page.url()).pathname === '/system/roles', page.url());
    check('登录后回到来源页', new URL(page.url()).search === '' && new URL(page.url()).pathname === '/system/roles');

    await page.locator('.ant-menu-item, .ant-menu-submenu-title').first().waitFor({ timeout: 20000 });
    const menuCount = await page.locator('.ant-menu-item, .ant-menu-submenu-title').count();
    check('后端动态菜单渲染', menuCount > 0, `${menuCount} 项`);
    // 顶栏弹出二级菜单显示图标（BaseMenu hasIcon 限制的补偿渲染）
    await page.locator('.ant-menu-submenu-title', { hasText: '系统管理' }).first().hover();
    await page.waitForTimeout(600);
    const subIcons = await page
      .locator('.ant-menu-submenu-popup .ant-pro-base-menu-horizontal-item-icon .anticon svg')
      .count();
    check('顶栏二级菜单图标渲染', subIcons >= 7, `期望>=7，实际 ${subIcons}`);

    check('无右侧设置按钮', (await page.locator('.ant-pro-setting-drawer-handle').count()) === 0);

    const layout = await page.evaluate(() => ({
      hasFooter: document.body.innerText.includes('Keel ©'),
      hasSider: Boolean(document.querySelector('.ant-pro-sider')),
      hasTopNav: Boolean(document.querySelector('.ant-pro-top-nav-header')),
    }));
    check('顶部导航布局生效', layout.hasTopNav);
    check('无侧边栏', !layout.hasSider);
    check('页脚已关闭', !layout.hasFooter);

    const routes = [
      ['/dashboard', '工作台'],
      ['/system/users', '用户管理'],
      ['/system/roles', '角色管理'],
      ['/system/orgs', '组织架构'],
      ['/infrastructure/dictionaries', '字典管理'],
      ['/infrastructure/files', '文件管理'],
      ['/infrastructure/jobs', '定时任务'],
      ['/account/security', '双因素认证'],
    ];
    for (const [path, title] of routes) {
      await page.goto(`${BASE}${path}`, { waitUntil: 'domcontentloaded' });
      const rendered = await page
        .locator('.ant-pro-page-container, .ant-page-header')
        .first()
        .waitFor({ state: 'visible', timeout: 20000 })
        .then(() => true)
        .catch(() => false);
      const textOk = (await page.locator('body').innerText()).includes(title);
      check(`页面可访问 ${path}`, rendered && textOk);
    }

    await page.goto(`${BASE}/system/users`, { waitUntil: 'domcontentloaded' });
    await page.locator('.ant-pro-table').first().waitFor({ timeout: 20000 });
    const header = await page.evaluate(() => ({
      headingRows: document.querySelectorAll('.ant-page-header-heading').length,
      breadcrumbs: document.querySelectorAll('.ant-breadcrumb').length,
    }));
    check('表格页无标题行', header.headingRows === 0, String(header.headingRows));
    check('面包屑保留', header.breadcrumbs > 0);

    for (const slug of ['operations', 'logins', 'requests']) {
      await page.goto(`${BASE}/system/logs/${slug}`, { waitUntil: 'domcontentloaded' });
      await page.waitForURL((url) => url.pathname === '/system/logs', { timeout: 20000 });
      check(`旧日志路由 ${slug} 重定向`, true);
    }
    await page.goto(`${BASE}/__e2e_unknown_route__`, { waitUntil: 'domcontentloaded' });
    await page.getByText('抱歉，你访问的页面不存在。').waitFor({ state: 'visible', timeout: 20000 });
    check('未注册的路径显示 404', true);

    check('无未捕获前端异常', pageErrors.length === 0, pageErrors.slice(0, 2).join(' | '));
  } finally {
    await browser.close();
  }

  const failed = results.filter((item) => !item.ok).length;
  console.log(`\n结果：${results.length - failed}/${results.length} 通过`);
  process.exit(failed === 0 ? 0 : 1);
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
