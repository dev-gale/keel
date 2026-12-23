const assert = require('node:assert/strict');
const { createCipheriv, createDecipheriv, createECDH, hkdfSync, randomBytes } = require('node:crypto');
const { test } = require('node:test');
const { loadPayloadTransport } = require('./payload-client.cjs');

const base = 'http://example.test/api/v1';
const protocol = 'keel/payload/v1';

async function setup({ maxRequests = 256, ttl = 300 } = {}) {
  const createPayloadTransport = await loadPayloadTransport();
  const keys = new Map();
  const state = { handshakes: 0, requests: [], transform: (response) => response };

  state.send = createPayloadTransport(base, async (input, init) => {
    const url = new URL(input);
    assert.equal(init.credentials, 'include');
    if (url.pathname === '/api/v1/auth/payload-key') {
      state.handshakes++;
      const client = JSON.parse(init.body);
      assert.equal(client.version, 'v1');
      const peer = createECDH('prime256v1');
      const publicKey = peer.generateKeys();
      const salt = randomBytes(16);
      const id = salt.toString('base64url');
      const secret = peer.computeSecret(Buffer.from(client.public_key, 'base64url'));
      keys.set(id, ['request', 'response'].map((direction) => hkdfSync('sha256', secret, salt, `${protocol} ${direction}`, 32)));
      return Response.json({ version: 'v1', key_id: id, public_key: publicKey.toString('base64url'), ttl_seconds: ttl, max_requests: maxRequests });
    }

    const [version, id, sequence, proof] = init.headers.get('X-Payload').split('.');
    assert.equal(version, 'v1');
    const [requestKey, responseKey] = keys.get(id);
    const nonce = Buffer.alloc(12);
    nonce.writeUInt32BE(Number(sequence), 8);
    const aad = [protocol, 'request', id, init.method, url.pathname + url.search,
      init.headers.get('Authorization') ?? '', init.headers.get('Idempotency-Key') ?? ''].join('\n');
    const sealed = proof ? Buffer.from(proof, 'base64url') : Buffer.from(init.body);
    assert.equal(init.headers.get('Content-Type'), proof ? null : 'application/octet-stream');
    const decipher = createDecipheriv('aes-256-gcm', requestKey, nonce);
    decipher.setAAD(Buffer.from(aad));
    decipher.setAuthTag(sealed.subarray(-16));
    const plain = Buffer.concat([decipher.update(sealed.subarray(0, -16)), decipher.final()]);
    state.requests.push({ sequence, plain, sealed, url });
    const status = url.pathname.endsWith('/empty') ? 204 : 401;
    const cipher = createCipheriv('aes-256-gcm', responseKey, nonce);
    cipher.setAAD(Buffer.from(`${aad}\nresponse\n${status}`));
    const output = Buffer.concat([cipher.update(status === 204 ? '' : '{"message":"expired"}'), cipher.final()]);
    const tag = cipher.getAuthTag();
    const headers = new Headers({
      'X-Payload': status === 204 ? `v1.${tag.toString('base64url')}` : 'v1',
    });
    headers.append('Set-Cookie', 'keel_refresh=opaque; HttpOnly; SameSite=Lax');
    headers.append('Set-Cookie', 'keel_mfa=; Max-Age=0; HttpOnly');
    if (status !== 204) headers.set('Content-Type', 'application/octet-stream');
    return state.transform(new Response(status === 204 ? null : Buffer.concat([output, tag]), { status, headers }));
  });
  return state;
}

test('concurrent calls share a handshake and authenticate JSON, empty responses and status', async () => {
  const state = await setup();
  const payload = '{"password":"sensitive"}';
  const [response, empty] = await Promise.all([
    state.send('/login?q=%E5%AD%97', { method: 'POST', body: payload, headers: { Authorization: 'Bearer opaque' } }),
    state.send('/empty'),
  ]);
  assert.equal(state.handshakes, 1);
  assert.deepEqual(state.requests.map((request) => Number(request.sequence)).sort(), [0, 1]);
  const posted = state.requests.find((request) => request.url.pathname.endsWith('/login'));
  assert.equal(posted.plain.toString(), `application/json\n${payload}`);
  assert.equal(posted.sealed.includes(Buffer.from('sensitive')), false);
  assert.equal(response.status, 401);
  assert.deepEqual(response.headers.getSetCookie(), [
    'keel_refresh=opaque; HttpOnly; SameSite=Lax', 'keel_mfa=; Max-Age=0; HttpOnly',
  ]);
  assert.deepEqual(await response.json(), { message: 'expired' });
  assert.equal(empty.status, 204);
  assert.equal(await empty.text(), '');
});

test('rotation, multipart framing and unsigned 428 recovery', async () => {
  const state = await setup({ maxRequests: 1 });
  const form = new FormData();
  form.append('file', new Blob(['private file']), 'file.txt');
  await state.send('/files', { method: 'POST', body: form, headers: { 'Idempotency-Key': 'test-id' } });
  const [contentType, multipart] = state.requests[0].plain.toString().split(/\n(.*)/s);
  assert.match(contentType, /^multipart\/form-data; boundary=/);
  assert.ok(multipart.includes('filename="file.txt"') && multipart.includes('private file'));
  await state.send('/empty');
  assert.equal(state.handshakes, 2);
  assert.deepEqual(state.requests.map((request) => request.sequence), ['0', '0']);

  const expired = await setup();
  expired.transform = () => new Response(null, { status: 428 });
  await assert.rejects(expired.send('/write', { method: 'POST' }), /428/);
  assert.equal(expired.requests.length, 1);
  expired.transform = (response) => response;
  await expired.send('/empty');
  assert.equal(expired.handshakes, 2);
});

test('client renews before the advertised deadline', async (t) => {
  let now = 10;
  t.mock.method(performance, 'now', () => now);
  const state = await setup({ ttl: 30 });
  await state.send('/empty');
  now += 14_999;
  await state.send('/empty');
  assert.equal(state.handshakes, 1);
  now++;
  await state.send('/empty');
  assert.equal(state.handshakes, 2);
});

test('client rejects plaintext errors, changed status and corrupted ciphertext', async () => {
  const state = await setup();
  state.transform = () => Response.json({ message: 'plaintext' }, { status: 401 });
  await assert.rejects(state.send('/login'), /401/);
  state.transform = (response) => new Response(response.body, { headers: response.headers, status: 403 });
  await assert.rejects(state.send('/login'), { name: 'OperationError' });
  state.transform = () => new Response(new Uint8Array(32), {
    status: 401, headers: { 'X-Payload': 'v1', 'Content-Type': 'application/octet-stream' },
  });
  await assert.rejects(state.send('/login'), { name: 'OperationError' });
});

test('falls back to plaintext when the server disables encryption', async () => {
  const createPayloadTransport = await loadPayloadTransport();
  const calls = [];
  const transport = createPayloadTransport(base, async (input, init) => {
    const url = new URL(input);
    calls.push({ path: url.pathname, headers: new Headers(init.headers), body: init.body });
    assert.equal(init.credentials, 'include');
    if (url.pathname === '/api/v1/auth/payload-key') {
      return Response.json({ version: 'v1', disabled: true });
    }
    return Response.json({ code: 0, data: { ok: true } });
  });

  const response = await transport('/login', {
    method: 'POST',
    body: '{"a":1}',
    headers: { 'Content-Type': 'application/json' },
  });
  assert.equal(response.status, 200);
  assert.deepEqual(await response.json(), { code: 0, data: { ok: true } });
  assert.equal(calls.length, 2);
  assert.equal(calls[1].path, '/api/v1/login');
  assert.equal(calls[1].headers.get('X-Payload'), null);
  assert.equal(calls[1].headers.get('Content-Type'), 'application/json');
  assert.equal(calls[1].body, '{"a":1}');

  await transport('/me');
  assert.equal(calls.length, 3);
  assert.equal(calls.filter((call) => call.path === '/api/v1/auth/payload-key').length, 1);
});
