/**
 * 统一请求层。
 *
 * 安全约束（与后端契约一致）：
 * - Access Token 只存内存，不写 localStorage / sessionStorage；
 * - Refresh Token 由后端写入 HttpOnly Cookie，前端不接触；
 * - 401 触发单飞刷新并重放原请求；刷新失败广播 auth:expired。
 */

export interface Envelope<T> {
  code: number;
  message: string;
  data: T;
  request_id?: string;
}

export interface PageData<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

export interface MenuNode {
  id: number;
  parent_id?: number | null;
  type: 'directory' | 'menu' | 'button';
  code: string;
  name: string;
  path: string;
  component: string;
  icon: string;
  sort: number;
  children?: MenuNode[];
}

export interface Profile {
  user: {
    id: number;
    username: string;
    nickname: string;
    email: string;
    phone: string;
    avatar: string;
    org_id?: number | null;
    status: string;
  };
  roles: string[];
  permissions: string[];
  menus: MenuNode[];
  features: { tenant: boolean };
}

export interface LoginResult {
  access_token?: string;
  access_expires_at?: string;
  profile?: Profile;
  mfa_required?: boolean;
  mfa_challenge_type?: 'verify' | 'enroll';
  mfa_challenge_token?: string;
  recovery_codes?: string[];
}

let accessToken = '';
let refreshing: Promise<boolean> | null = null;

export function setAccessToken(token: string) {
  accessToken = token;
}

export function clearClientSession() {
  accessToken = '';
}

export function getAccessToken() {
  return accessToken;
}

export const BASE = '/api/v1';
const PAYLOAD_HEADER = "X-Payload";
const VERSION = "v1";
const PROTOCOL = `keel/payload/${VERSION}`;
const BINARY_TYPE = "application/octet-stream";
const encoder = new TextEncoder();

function encodeWire(bytes: Uint8Array) {
  return btoa(String.fromCharCode(...bytes))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replace(/=+$/, "");
}

function decodeWire(value: string, size: number) {
  if (
    value.length !== Math.ceil((size * 8) / 6) ||
    !/^[A-Za-z0-9_-]+$/.test(value)
  ) {
    throw new Error("加密接口返回的数据格式无效");
  }
  const bytes = Uint8Array.from(
    atob(value.replaceAll("-", "+").replaceAll("_", "/")),
    (char) => char.charCodeAt(0),
  );
  if (encodeWire(bytes) !== value) {
    throw new Error("加密接口返回的数据格式无效");
  }
  return bytes;
}

interface PayloadChannel {
  id: string;
  requestKey: CryptoKey;
  responseKey: CryptoKey;
  renewAt: number;
  nextSequence: number;
  maxRequests: number;
}

type PayloadOptions = Omit<RequestInit, "body"> & { body?: string | FormData };

async function negotiate(
  base: string,
  send: typeof fetch,
  signal?: AbortSignal | null,
): Promise<PayloadChannel> {
  const subtle = globalThis.crypto?.subtle;
  if (!subtle) {
    throw new Error("加密接口需要支持 Web Crypto 的安全上下文");
  }
  const { publicKey, privateKey } = await subtle.generateKey(
    { name: "ECDH", namedCurve: "P-256" },
    false,
    ["deriveBits"],
  );
  const publicBytes = new Uint8Array(await subtle.exportKey("raw", publicKey));
  const started = performance.now();
  const reply = await send(`${base}/auth/payload-key`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      version: VERSION,
      public_key: encodeWire(publicBytes),
    }),
    credentials: "include",
    cache: "no-store",
    redirect: "error",
    signal,
  });
  if (!reply.ok) {
    throw new Error("无法建立接口加密会话");
  }
  const key = await reply.json();
  if (
    !key ||
    key.version !== VERSION ||
    typeof key.key_id !== "string" ||
    typeof key.public_key !== "string" ||
    !Number.isInteger(key.ttl_seconds) ||
    key.ttl_seconds <= 15 ||
    key.ttl_seconds > 300 ||
    !Number.isInteger(key.max_requests) ||
    key.max_requests < 1 ||
    key.max_requests > 256
  ) {
    throw new Error("加密接口的握手参数无效");
  }
  const salt = decodeWire(key.key_id, 16);
  const peer = await subtle.importKey(
    "raw",
    decodeWire(key.public_key, 65),
    { name: "ECDH", namedCurve: "P-256" },
    false,
    [],
  );
  const secret = await subtle.deriveBits(
    { name: "ECDH", public: peer },
    privateKey,
    256,
  );
  const material = await subtle
    .importKey("raw", secret, "HKDF", false, ["deriveKey"])
    .finally(() => {
      new Uint8Array(secret).fill(0);
    });
  const [requestKey, responseKey] = await Promise.all(
    (["request", "response"] as const).map((direction) =>
      subtle.deriveKey(
        {
          name: "HKDF",
          hash: "SHA-256",
          salt,
          info: encoder.encode(`${PROTOCOL} ${direction}`),
        },
        material,
        { name: "AES-GCM", length: 256 },
        false,
        [direction === "request" ? "encrypt" : "decrypt"],
      ),
    ),
  );
  const renewAt = started + (key.ttl_seconds - 15) * 1000;
  if (performance.now() >= renewAt) {
    throw new Error("接口加密握手超时");
  }
  return {
    id: key.key_id,
    requestKey,
    responseKey,
    renewAt,
    nextSequence: 0,
    maxRequests: key.max_requests,
  };
}

async function frameBody(
  body: string | FormData | undefined,
  headers: Headers,
) {
  if (body === undefined) {
    return new Uint8Array();
  }
  const source = new Response(body);
  const contentType =
    typeof body === "string"
      ? (headers.get("Content-Type") ?? "application/json")
      : source.headers.get("Content-Type");
  const prefix = encoder.encode(`${contentType}\n`);
  const bytes = new Uint8Array(await source.arrayBuffer());
  const framed = new Uint8Array(prefix.length + bytes.length);
  framed.set(prefix);
  framed.set(bytes, prefix.length);
  return framed;
}

export function createPayloadTransport(
  base: string,
  send: typeof fetch = fetch,
) {
  let channel: PayloadChannel | undefined;
  let pending: Promise<void> | undefined;

  return async (
    path: string,
    options: PayloadOptions = {},
  ): Promise<Response> => {
    while (
      !channel ||
      channel.nextSequence >= channel.maxRequests ||
      performance.now() >= channel.renewAt
    ) {
      pending ??= negotiate(base, send, options.signal)
        .then((next) => {
          channel = next;
        })
        .finally(() => {
          pending = undefined;
        });
      await pending;
    }
    const key = channel;
    const sequence = key.nextSequence++;
    const nonce = new Uint8Array(12);
    new DataView(nonce.buffer).setUint32(8, sequence);
    const url = new URL(`${base}${path}`, globalThis.location?.origin);
    url.hash = "";
    if (!url.search) url.search = "";
    const method = (options.method ?? "GET").toUpperCase();
    const headers = new Headers(options.headers);
    const aad = [
      PROTOCOL,
      "request",
      key.id,
      method,
      url.pathname + url.search,
      headers.get("Authorization") ?? "",
      headers.get("Idempotency-Key") ?? "",
    ].join("\n");
    const plain = await frameBody(options.body, headers);
    const encrypted = new Uint8Array(
      await crypto.subtle.encrypt(
        { name: "AES-GCM", iv: nonce, additionalData: encoder.encode(aad) },
        key.requestKey,
        plain,
      ),
    );
    const marker = `${VERSION}.${key.id}.${sequence}`;
    const hasBody = options.body !== undefined;
    headers.set(
      PAYLOAD_HEADER,
      hasBody ? marker : `${marker}.${encodeWire(encrypted)}`,
    );
    if (hasBody) {
      headers.set("Content-Type", BINARY_TYPE);
    } else {
      headers.delete("Content-Type");
    }
    const response = await send(url, {
      ...options,
      method,
      headers,
      body: hasBody ? encrypted : undefined,
      credentials: "include",
      cache: "no-store",
      redirect: "error",
    });
    const responseMarker = response.headers.get(PAYLOAD_HEADER);
    const bodyless =
      method === "HEAD" || [204, 205, 304].includes(response.status);
    let sealed: ArrayBuffer | Uint8Array<ArrayBuffer>;
    if (bodyless && responseMarker?.startsWith(`${VERSION}.`)) {
      sealed = decodeWire(responseMarker.slice(VERSION.length + 1), 16);
    } else if (
      !bodyless &&
      responseMarker === VERSION &&
      response.headers.get("Content-Type") === BINARY_TYPE
    ) {
      sealed = await response.arrayBuffer();
    } else {
      if (response.status === 428 && channel === key) channel = undefined;
      throw new Error(
        `加密接口拒绝请求或返回了无效响应（HTTP ${response.status}）`,
      );
    }
    const decoded = await crypto.subtle.decrypt(
      {
        name: "AES-GCM",
        iv: nonce,
        additionalData: encoder.encode(`${aad}\nresponse\n${response.status}`),
      },
      key.responseKey,
      sealed,
    );
    if (bodyless && decoded.byteLength !== 0) {
      throw new Error("加密接口的空响应格式无效");
    }
    const responseHeaders = new Headers(response.headers);
    responseHeaders.delete("Content-Length");
    responseHeaders.delete("Content-Type");
    responseHeaders.delete("Content-Encoding");
    if (!bodyless) responseHeaders.set("Content-Type", "application/json");
    return new Response(bodyless ? null : decoded, {
      status: response.status,
      headers: responseHeaders,
    });
  };
}

const sendPayload = createPayloadTransport(BASE);

function notifyExpired() {
  clearClientSession();
  window.dispatchEvent(new CustomEvent('auth:expired'));
}

export const AUTH_EXPIRED = '登录状态已失效';

async function parse<T>(response: Response): Promise<T> {
  if (response.status === 204) {
    return undefined as T;
  }
  const contentType = response.headers.get('content-type') ?? '';
  if (!contentType.includes('application/json')) {
    throw new Error(`服务异常（HTTP ${response.status}）`);
  }
  const text = await response.text();
  if (!text) {
    return undefined as T;
  }
  const payload = JSON.parse(text) as Envelope<T>;
  if (!response.ok || payload.code !== 0) {
    const err: Error & { code?: number } = new Error(payload.message || '请求失败');
    err.code = payload.code;
    throw err;
  }
  return payload.data;
}

async function sendOrNetworkError(path: string, options: RequestOptions): Promise<Response> {
  try {
    return await send(path, options);
  } catch (error) {
    if (error instanceof TypeError) {
      throw new Error('网络异常，请稍后重试');
    }
    throw error;
  }
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  formData?: FormData;
  headers?: Record<string, string>;
  skipAuth?: boolean;
  skipRefresh?: boolean;
  signal?: AbortSignal;
}

async function send(path: string, options: RequestOptions): Promise<Response> {
  const headers: Record<string, string> = { ...(options.headers ?? {}) };
  if (accessToken && !options.skipAuth) {
    headers.Authorization = `Bearer ${accessToken}`;
  }
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  return sendPayload(path, {
    method: options.method ?? 'GET',
    headers,
    body: options.formData ?? (options.body !== undefined ? JSON.stringify(options.body) : undefined),
    signal: options.signal,
  });
}

export const REQUEST_TIMEOUT_MS = 15_000;

function isAbortError(error: unknown): boolean {
  return error instanceof Error && error.name === 'AbortError';
}

/** 组合调用方 signal 与默认超时（F-82）：AbortError 在此转成可读错误，不向上冒泡原始异常。 */
async function sendWithTimeout(path: string, options: RequestOptions): Promise<Response> {
  if (options.signal?.aborted) {
    throw new Error('请求已取消');
  }
  const controller = new AbortController();
  let timedOut = false;
  const abortFromCaller = () => controller.abort();
  options.signal?.addEventListener('abort', abortFromCaller);
  const timer = setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, REQUEST_TIMEOUT_MS);
  try {
    return await sendOrNetworkError(path, { ...options, signal: controller.signal });
  } catch (error) {
    if (timedOut) {
      throw new Error('请求超时，请稍后重试');
    }
    if (controller.signal.aborted || isAbortError(error)) {
      throw new Error('请求已取消');
    }
    throw error;
  } finally {
    clearTimeout(timer);
    options.signal?.removeEventListener('abort', abortFromCaller);
  }
}

async function refreshOnce(): Promise<boolean> {
  if (refreshing) {
    return refreshing;
  }
  refreshing = (async () => {
    try {
      const response = await send('/auth/refresh', {
        method: 'POST',
        skipAuth: true,
        skipRefresh: true,
      });
      if (!response.ok) {
        return false;
      }
      const result = await parse<LoginResult>(response);
      if (!result.access_token) {
        return false;
      }
      accessToken = result.access_token;
      return true;
    } catch {
      return false;
    } finally {
      refreshing = null;
    }
  })();
  return refreshing;
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  let response = await sendWithTimeout(path, options);
  if (response.status === 401 && !options.skipAuth && !options.skipRefresh) {
    const ok = await refreshOnce();
    if (!ok) {
      notifyExpired();
      throw new Error(AUTH_EXPIRED);
    }
    response = await sendWithTimeout(path, options);
    if (response.status === 401) {
      notifyExpired();
      throw new Error(AUTH_EXPIRED);
    }
  }
  try {
    return await parse<T>(response);
  } catch (error) {
    if (isAbortError(error)) {
      throw new Error('请求已取消');
    }
    throw error;
  }
}

export async function refreshSession(): Promise<Profile | undefined> {
  try {
    const response = await send('/auth/refresh', {
      method: 'POST',
      skipAuth: true,
      skipRefresh: true,
    });
    if (!response.ok) {
      return undefined;
    }
    const result = await parse<LoginResult>(response);
    if (result.access_token) {
      accessToken = result.access_token;
    }
    return result.profile;
  } catch {
    return undefined;
  }
}

export async function loginRequest(
  tenantCode: string | undefined,
  username: string,
  password: string,
  captchaID?: string,
  captchaCode?: string,
): Promise<LoginResult> {
  const result = await apiRequest<LoginResult>('/auth/login', {
    method: 'POST',
    skipAuth: true,
    skipRefresh: true,
    body: {
      tenant_code: tenantCode || 'default',
      username,
      password,
      captcha_id: captchaID,
      captcha_code: captchaCode,
    },
  });
  if (result.access_token) {
    accessToken = result.access_token;
  }
  return result;
}

export async function logoutRequest(): Promise<void> {
  try {
    await apiRequest('/auth/logout', { method: 'POST' });
  } finally {
    clearClientSession();
  }
}

export function getCaptcha() {
  return apiRequest<{ enabled: boolean; captcha_id?: string; image?: string }>('/auth/captcha', {
    skipAuth: true,
    skipRefresh: true,
  });
}

export function getOIDCProviders() {
  return apiRequest<{ name: string; display_name: string; login_url: string }[]>('/auth/oidc/providers', {
    skipAuth: true,
    skipRefresh: true,
  });
}

export function switchTenant(targetTenantID: number) {
  return apiRequest<LoginResult>('/auth/switch-tenant', {
    method: 'POST',
    body: { target_tenant_id: targetTenantID },
  }).then((result) => {
    if (result.access_token) {
      accessToken = result.access_token;
    }
    return result;
  });
}
