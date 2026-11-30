#!/usr/bin/env node
/**
 * 端到端：MFA 首登绑定（enroll）完整流程。
 *
 * 前置条件：
 *   1. 后端 (8080) 与前端 dev server (8000) 已启动；
 *   2. 后端需以 MFA_REQUIRE_SUPER=true 启动（enroll 挑战只在 require_super + super_admin 触发）；
 *   3. admin 账号未开启 MFA（R-10：脚本会临时给 admin 绑定 MFA 拿到会话，结束时重置还原）。
 *
 * 流程：admin API 登录 → admin 走 enroll 拿会话 → 创建随机测试用户（super_admin 角色）→
 *       浏览器登录测试用户 → 扫码页（QRCode + secret）→ 提交动态码 → 恢复码弹窗 →
 *       确认已保存进入系统 → 再次登录走 verify → 清理测试用户并重置 admin MFA。
 */
const crypto = require('node:crypto');
const { chromium } = require('playwright');
const { loadPayloadTransport } = require('./payload-client.cjs');

const BASE = process.env.E2E_BASE_URL || 'http://127.0.0.1:8000';
const API = process.env.E2E_API_URL || 'http://127.0.0.1:8080';
const USERNAME = process.env.E2E_USERNAME || 'admin';
const PASSWORD = process.env.E2E_PASSWORD || '';
const TENANT = process.env.E2E_TENANT || 'default';

const results = [];
function check(name, ok, detail) {
  results.push({ name, ok });
  console.log(`${ok ? 'PASS' : 'FAIL'} ${name}${detail ? ` (${detail})` : ''}`);
}

function base32Decode(input) {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  let bits = 0;
  let value = 0;
  const out = [];
  for (const ch of input.toUpperCase().replace(/=+$/, '').replace(/\s/g, '')) {
    const idx = alphabet.indexOf(ch);
    if (idx === -1) continue;
    value = (value << 5) | idx;
    bits += 5;
    if (bits >= 8) {
      out.push((value >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }
  return Buffer.from(out);
}

function totpCode(secretBase32, at = Date.now()) {
  const key = base32Decode(secretBase32);
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 1000 / 30)));
  const hmac = crypto.createHmac('sha1', key).update(counter).digest();
  const offset = hmac[hmac.length - 1] & 0x0f;
  const code =
    (((hmac[offset] & 0x7f) << 24) | (hmac[offset + 1] << 16) | (hmac[offset + 2] << 8) | hmac[offset + 3]) %
    10 ** 6;
  return String(code).padStart(6, '0');
}

async function main() {
  const createPayloadTransport = await loadPayloadTransport();
  const send = createPayloadTransport(`${API}/api/v1`);
  async function call(path, options) {
    const response = await send(path, options);
    const payload = await response.json().catch(() => ({}));
    return { status: response.status, payload, data: payload?.data };
  }

  const suffix = `${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  const testUsername = `mfae2e-${suffix}`.toLowerCase();
  const testPassword = `E2eMfa@${suffix}A1`;
  let adminToken = '';
  let adminId = 0;
  let testUserId = 0;
  let browser;

  const login = async (page, username, password) => {
    await page.goto(`${BASE}/user/login`, { waitUntil: 'domcontentloaded' });
    await page.getByPlaceholder('管理员账号').fill(username);
    await page.getByPlaceholder('请输入密码').fill(password);
    await page.getByRole('button', { name: /登/ }).first().click();
  };

  try {
    const adminLogin = await call('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ tenant_code: TENANT, username: USERNAME, password: PASSWORD }),
    });
    if (adminLogin.status === 200 && adminLogin.data?.access_token) {
      check('admin 登录', false, '后端未开启 MFA_REQUIRE_SUPER，无法产生 enroll 挑战');
      process.exit(1);
    }
    check(
      'admin 登录返回 enroll 挑战',
      adminLogin.status === 200 &&
        adminLogin.data?.mfa_required === true &&
        adminLogin.data?.mfa_challenge_type === 'enroll',
      String(adminLogin.status),
    );
    const challengeToken = adminLogin.data?.mfa_challenge_token;

    const setup = await call('/auth/mfa/enroll/setup', {
      method: 'POST',
      body: JSON.stringify({ challenge_token: challengeToken }),
    });
    check(
      'admin enroll setup 返回 secret 与 otpauth_url',
      setup.status === 200 && Boolean(setup.data?.secret) && String(setup.data?.otpauth_url || '').startsWith('otpauth://totp/'),
      String(setup.status),
    );

    const confirm = await call('/auth/mfa/enroll/confirm', {
      method: 'POST',
      body: JSON.stringify({ challenge_token: challengeToken, code: totpCode(setup.data.secret) }),
    });
    adminToken = confirm.data?.access_token || '';
    adminId = confirm.data?.profile?.user?.id || 0;
    check(
      'admin enroll confirm 返回会话与恢复码',
      Boolean(adminToken) && (confirm.data?.recovery_codes?.length || 0) > 0,
      String(confirm.status),
    );
    const auth = { Authorization: `Bearer ${adminToken}` };

    const roles = await call('/roles?page_size=100', { headers: auth });
    const superRole = (roles.data?.items || []).find((item) => item.code === 'super_admin');
    check('查到 super_admin 角色', Boolean(superRole?.id));

    const created = await call('/users', {
      method: 'POST',
      headers: auth,
      body: JSON.stringify({
        username: testUsername,
        password: testPassword,
        nickname: 'MFA E2E 测试用户',
        role_ids: superRole ? [superRole.id] : [],
      }),
    });
    testUserId = created.data?.id || 0;
    check('创建测试用户（super_admin）', Boolean(testUserId), String(created.status));

    browser = await chromium.launch({ channel: process.env.E2E_CHANNEL || undefined });
    const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
    const pageErrors = [];
    page.on('pageerror', (error) => pageErrors.push(error.message));

    await login(page, testUsername, testPassword);
    await page.waitForURL((url) => url.pathname.startsWith('/user/login/mfa'), { timeout: 25000 });
    check('首登跳转 MFA 绑定页', true);

    await page.locator('.ant-qrcode').waitFor({ state: 'visible', timeout: 20000 });
    check('渲染绑定二维码', true);
    const secret = await page
      .locator('code')
      .evaluateAll((nodes) => nodes.map((node) => node.textContent?.trim() || '').find((text) => /^[A-Z2-7]+=*$/.test(text) && text.length >= 16));
    check('页面展示可复制的 secret', Boolean(secret), secret ? `${secret.slice(0, 4)}…` : '未找到');

    await page.getByPlaceholder('请输入 6 位动态码').fill(totpCode(secret, Date.now() + 30000));
    await page.getByRole('button', { name: /登/ }).first().click();

    await page.getByText('请妥善保存以下恢复码').waitFor({ state: 'visible', timeout: 20000 });
    const codeCount = await page.locator('.ant-modal code').count();
    check('绑定成功弹出恢复码', codeCount > 0, `${codeCount} 个`);

    await page.getByRole('button', { name: '确认已保存' }).click();
    await page.getByRole('button', { name: '已保存，关闭' }).click();
    await page.waitForURL((url) => !url.pathname.startsWith('/user/'), { timeout: 25000 });
    check('确认已保存后进入系统', true, page.url());
    check('无未捕获前端异常（enroll）', pageErrors.length === 0, pageErrors.slice(0, 2).join(' | '));

    const secondPage = await (await browser.newContext({ viewport: { width: 1440, height: 900 } })).newPage();
    await login(secondPage, testUsername, testPassword);
    await secondPage.waitForURL((url) => url.pathname.startsWith('/user/login/mfa'), { timeout: 25000 });
    await secondPage.getByText('请输入验证器中的 6 位动态码').waitFor({ state: 'visible', timeout: 20000 });
    check('再次登录进入 verify 流程', true);
    await secondPage.getByPlaceholder('请输入 6 位动态码').fill(totpCode(secret, Date.now() + 30000));
    await secondPage.getByRole('button', { name: /登/ }).first().click();
    await secondPage.waitForURL((url) => !url.pathname.startsWith('/user/'), { timeout: 25000 });
    check('verify 动态码登录成功', true, secondPage.url());
  } finally {
    if (adminToken) {
      if (testUserId) {
        const removed = await call(`/users/${testUserId}`, { method: 'DELETE', headers: { Authorization: `Bearer ${adminToken}` } });
        console.log(`${removed.status === 200 ? 'PASS' : 'FAIL'} 清理测试用户 ${testUsername}`, `(${removed.status})`);
      }
      if (adminId) {
        const reset = await call(`/users/${adminId}/mfa/reset`, { method: 'POST', headers: { Authorization: `Bearer ${adminToken}` } });
        console.log(`${reset.status === 200 ? 'PASS' : 'FAIL'} 重置 admin MFA（保持 R-10）`, `(${reset.status})`);
      }
    }
    if (browser) await browser.close();
  }

  const failed = results.filter((item) => !item.ok).length;
  console.log(`\n结果：${results.length - failed}/${results.length} 通过`);
  process.exit(failed === 0 ? 0 : 1);
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
