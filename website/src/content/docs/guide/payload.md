---
title: 应用层加密
description: ECDH P-256 握手、HKDF-SHA256 派生、AES-256-GCM 双向收发，豁免清单、粘性路由要求与调试方法。
---

## 它解决什么问题

Keel 的 `/api/v1/*` 默认全量启用应用层加密。它在 HTTPS 之外再加一层：

- **防内部链路明文**：服务之间、代理之间、日志采集点上，请求体与响应体仍是密文
- **防中间代理篡改**：AAD 绑定 method、URI、Authorization，任一字段被改都会解密失败
- **防重放**：每个密钥最多 256 个 sequence，位图记录，用过的 sequence 再出现即 409

它不是 HTTPS 的替代品。没有 HTTPS，`Authorization` 头本身仍是明文，
Token 会在网络上裸奔。两者必须同时启用。

## 三层密钥派生

```text
1. ECDH P-256
   客户端生成临时密钥对，POST 公钥到 /api/v1/auth/payload-key
   服务端生成临时密钥对，返回 key_id + 公钥
   → 共享密钥（32 字节）

2. HKDF-SHA256
   info = "keel/payload/v1 request|response"
   salt = key_id（16 字节随机盐）
   → 请求密钥 32 字节 + 响应密钥 32 字节

3. AES-256-GCM
   每个方向一个 AEAD
   请求 AAD = key_id + method + URI + Authorization + Idempotency-Key
   响应 AAD = 同一组 + status
```

服务端实现：

```go
// server/internal/platform/payload/keys.go
const (
	version      = "v1"
	protocol     = "keel/payload/" + version
	keyTTL       = 5 * time.Minute
	maxKeys      = 4096
	maxRequests  = 256
	keyIDSize    = 16
	keyBodyLimit = 1024
)

func (t *Transport) Handshake(c *gin.Context) {
	...
	peer, err := ecdh.P256().NewPublicKey(publicBytes)
	if err != nil {
		reject(c, http.StatusBadRequest)
		return
	}
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		reject(c, http.StatusInternalServerError)
		return
	}
	secret, err := private.ECDH(peer)
	if err != nil {
		reject(c, http.StatusBadRequest)
		return
	}
	defer clear(secret)
	var salt [keyIDSize]byte
	rand.Read(salt[:])
	id := wireEncoding.EncodeToString(salt[:])
	request, err := derive(secret, salt[:], "request")
	...
	response, err := derive(secret, salt[:], "response")
	...
	if !t.register(id, request, response) {
		reject(c, http.StatusServiceUnavailable)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"version": version, "key_id": id,
		"public_key":  wireEncoding.EncodeToString(private.PublicKey().Bytes()),
		"ttl_seconds": int(keyTTL / time.Second), "max_requests": maxRequests,
	})
}

func derive(secret, salt []byte, direction string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, secret, salt, protocol+" "+direction, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
```

关键选择：

- **ECDH 是临时的**。每次握手都生成新的服务端密钥对，用完即弃。
  因此没有长期私钥可以泄漏，前向保密由协议本身提供
- **`key_id` 同时是 HKDF 的 salt**。它由服务端随机生成，绑定一次握手。
  客户端无法预测它，因此无法预计算密钥
- **两个方向两个密钥**。请求密钥与响应密钥不同，防止把一个方向的密文当作另一个方向重放
- **`defer clear(secret)` / `defer clear(key)`**。Go 1.21+ 的 `clear` 在内联后可确保
  编译器不把敏感字节留在栈上

## 握手端点

```text
POST /api/v1/auth/payload-key
Content-Type: application/json
Body: {"version":"v1","public_key":"<base64url 65 字节>"}

200 OK
{"version":"v1","key_id":"<base64url 16 字节>","public_key":"<base64url 65 字节>",
 "ttl_seconds":300,"max_requests":256}
```

这个路由在 payload 中间件**之前**注册，否则无法建立第一条通道：

```go
// server/internal/app/app.go
payloadTransport := payload.New(logger)
api.POST("/auth/payload-key", payloadTransport.Handshake)
api.Use(payloadTransport.Middleware((cfg.Storage.MaxUploadMB + 1) << 20))
```

注意 `api.POST` 之后才 `api.Use`——Gin 的中间件只对在其后注册的路由生效。

## 报文格式

```text
X-Payload: v1.<key_id>.<seq>.<tag>
```

- **3 段**（带 body）：密文放在请求体里，`Content-Type: application/octet-stream`
- **4 段**（无 body）：第 4 段是空体证明 tag，`ContentLength` 必须为 0

区分标准是"有没有 body"而不是 HTTP 方法：GET 通常无 body，POST 通常有 body，
但协议本身不按方法判定。前端就是这么实现的：

```ts
// frontend/src/services/request.ts
const marker = `${VERSION}.${key.id}.${sequence}`;
const hasBody = options.body !== undefined;
headers.set(PAYLOAD_HEADER, hasBody ? marker : `${marker}.${encodeWire(encrypted)}`);
```

body 的原文结构是 `Content-Type + "\n" + 原始字节`。
这样 `Content-Type` 也被 GCM 保护，无法被中间人从 `application/json` 改成
`text/plain` 绕过解析。

```go
// middleware.go
aad := strings.Join([]string{protocol, "request", parts[1], r.Method, r.URL.RequestURI(),
	r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")}, "\n")
```

AAD 绑定七个字段：协议标识、方向、`key_id`、method、完整 request URI、
`Authorization`、`Idempotency-Key`。改任何一个都会解密失败——所以 URL 里的 `:id` 也不能被替换。

响应方向的 AAD 在同一串之后追加方向与状态码：

```go
// middleware.go
responseAAD := []byte(aad + "\nresponse\n" + strconv.Itoa(status))
```

**状态码也被加密保护**。中间人无法把 403 改成 200，否则客户端解密失败。
这也是为什么响应体必须整体缓冲（`bufferedWriter`）——必须知道最终状态码才能封包。

nonce 是 12 字节，后 4 字节写 sequence：

```go
var nonce [12]byte
binary.BigEndian.PutUint32(nonce[8:], uint32(sequence))
```

前 8 字节为零。这在同一个 key 下是安全的，因为 sequence 从 0 单调递增到 255，
不会重复；跨 key 不重复是因为密钥本身不同。

## 重放防护

每个通道维护一个 256 位的位图：

```go
type channel struct {
	request, response cipher.AEAD
	expires           time.Time
	mu                sync.Mutex
	used              [maxRequests / 64]uint64
}
```

`claim(sequence)` 用 CAS 设置位并返回是否首次。已用过的 sequence 再出现返回 409 Conflict。

这是**强重放防护**而不是时间窗防护：即使攻击者在 1 秒内重放，也会被拒绝。
代价是同一个 key 只能用 256 次，客户端必须主动轮换。

## 密钥生命周期

| 约束 | 值 | 行为 |
| --- | --- | --- |
| TTL | 5 分钟 | 过期后 428 Precondition Required |
| 单 key 请求上限 | 256 | 用尽后 428 |
| 服务端并发通道上限 | 4096 | 超出后握手返回 503 |

前端在 `ttl_seconds - 15` 秒处主动换新密钥：

```ts
// frontend/src/services/request.ts
const renewAt = started + (key.ttl_seconds - 15) * 1000;
```

提前 15 秒是留给最后一个请求的余量。收到 428 时丢弃当前通道重新握手：

```ts
// frontend/src/services/request.ts
if (response.status === 428 && channel === key) channel = undefined;
```

## 豁免清单

以下路由不走 payload 加密：

```go
// server/internal/platform/payload/middleware.go
func exempt(c *gin.Context) bool {
	if c.Request.Method != http.MethodGet {
		return false
	}
	switch c.FullPath() {
	case "/api/v1/auth/oidc/:provider/login", "/api/v1/auth/oidc/:provider/callback",
		"/api/v1/files/:id/download":
		return true
	}
	return false
}
```

加上在 payload 中间件之前注册的 `POST /api/v1/auth/payload-key`，一共四类豁免：

| 路由 | 为什么豁免 |
| --- | --- |
| `POST /api/v1/auth/payload-key` | 握手本身，没有密钥可用 |
| `GET /api/v1/auth/oidc/:provider/login` | 浏览器 302 跳转到 IdP，无法带自定义头 |
| `GET /api/v1/auth/oidc/:provider/callback` | IdP 回调，同上 |
| `GET /api/v1/files/:id/download` | 需要在浏览器里直接打开/下载，不支持自定义头 |

文件下载的安全性由**下载票据**保证，而不是 payload：
先调 `POST /api/v1/files/:id/download-ticket`（走加密 + 授权）拿到 60 秒有效的一次性票据，
再带票据访问 `GET /api/v1/files/:id/download`。这条路由因此不在 `sys_apis` 里注册，
`verifyRouteRegistry` 对它做了显式豁免：

```go
// server/internal/app/app.go
if key == "GET /api/v1/files/:id/download" {
	continue // The download ticket carries authorization from the issuance route.
}
```

其他一切——包括登录、刷新、登出——都在加密通道内。

## 无开关

`/api/v1/*` 上的 payload 中间件是**全局启用**的。没有 `payload_enabled: false` 这样的配置项。

这是一个有意的产品决定：加密要么全链路一致，要么等于没有。如果允许部分路由明文，
攻击者只需要找那条明文路由就够了。如果某个部署场景确实不需要（例如全在内网、
已经有 mTLS），那就不要暴露 `/api/v1/*` 到不可信网络。

代价是所有非浏览器客户端都要自己实现握手与加解密（约 150 行代码），
这也是为什么本页的"调试方法"很重要。

## 粘性路由要求

**这是多实例部署最容易踩的坑。**

```go
type Transport struct {
	logger *slog.Logger
	mu     sync.Mutex
	keys   map[string]*channel   // 单实例内存
}
```

`keys` 是进程内 map。客户端在实例 A 上握手拿到的 `key_id`，只有在实例 A 上才存在对应通道。
请求被负载均衡打到实例 B，`lookup` 返回 `nil`，直接 428。

因此 LB 必须按 **`key_id`（或客户端会话）粘住同一实例**。Nginx 需要先提取 key 段再哈希：

```nginx
map $http_x_payload $keel_payload_key {
    default             "";
    "~^v1\.(?<k>[^.]+)" $k;
}

upstream keel_backend {
    hash $keel_payload_key consistent;
    server 10.0.0.1:8080;
    server 10.0.0.2:8080;
}
```

不能直接写 `hash $http_x_payload consistent`：`X-Payload` 的值是 `v1.<key_id>.<seq>`，
`seq` 每个请求都不同，对整个字符串哈希会让同一通道的请求分散到不同实例。

握手后 5 分钟内不可漂移。如果你的 LB 无法做这种亲和，有两条路：

1. 把 payload 通道改成共享存储（Redis）——代价是每次请求多一次 Redis 往返
2. 部署单 API 进程，或确保同一客户端的握手与后续请求固定到同一 API 进程

第二种更符合当前设计。具体配置见 [部署与运维](/keel/guide/deploy/)。

## 调试方法

**先看前端的实现。** 前端每次请求都走同一条加解密路径：

```ts
// frontend/src/services/request.ts
const response = await send(url, { ...options, method, headers, body: hasBody ? encrypted : undefined });
```

在浏览器 DevTools 里你能看到 `X-Payload` 头与握手请求，
但请求体和响应体是密文，无法直接读。要看清文有两种做法。

**方式一：用实现了握手的最小客户端。**

`server/internal/platform/payload/middleware_test.go` 里有完整的握手 + 加解密实现，
可以照着写一个 Go 或 Node 的小客户端。核心步骤：

```text
1. ecdh.GenerateKey(ecdh.P256())
2. POST /api/v1/auth/payload-key {version:"v1", public_key: b64url(pub.Bytes())}
3. 读 key_id / public_key / ttl_seconds / max_requests
4. secret = private.ECDH(serverPub)
5. keyReq  = HKDF-SHA256(secret, salt=key_id, info="keel/payload/v1 request", 32)
   keyResp = HKDF-SHA256(secret, salt=key_id, info="keel/payload/v1 response", 32)
6. body  = Content-Type + "\n" + json bytes
7. aad   = "keel/payload/v1\nrequest\n" + key_id + "\n" + method + "\n" + uri + "\n" + authorization + "\n" + idempotencyKey
8. ciphertext = AES-256-GCM-Seal(keyReq, nonce(seq), body, aad)
9. Header: X-Payload: v1.<key_id>.<seq>
   Content-Type: application/octet-stream
```

响应解密时 AAD 追加 `"\nresponse\n" + status`，且响应 body 的原文也是
`Content-Type + "\n" + JSON`（前端解密后会从这段前缀里还原 `Content-Type`）。

**方式二：直接跑 Go 测试。**

`server/internal/platform/payload/middleware_test.go` 里有可运行的参考实现，四个用例覆盖主要路径：

| 测试 | 覆盖内容 |
| --- | --- |
| `TestEncryptedRoundTrip` | 握手 + 加解密往返 |
| `TestEncryptedRejectionAndReplay` | 格式拒绝与 sequence 重放 |
| `TestExemptRoutesAndMultipart` | 豁免路由与 multipart 上传 |
| `TestPanicResponseStaysEncrypted` | panic 响应仍以密文返回 |

```bash
cd server && go test ./internal/platform/payload/ -run TestEncrypted -v
```

照着第一个用例的客户端代码写你的调试工具，比从零实现可靠得多。

不要在本地为了调试去改 `exempt` 列表——那是个容易误提交的改动，
而且会让你的调试结果与生产路径不一致。

**常见状态码**

| 状态码 | 含义 | 处理 |
| --- | --- | --- |
| 428 | 无 `X-Payload` 头、key 不存在或已过期 | 重新握手 |
| 400 | 格式错误、解密失败、AAD 不匹配 | 检查 AAD 字段顺序与编码 |
| 409 | sequence 已使用 | 换新 key，不要重试同一个 sequence |
| 413 | body 超过上限 | 默认 2 MiB；上传路由按 `max_upload_mb + 1` 放宽 |
| 503 | 服务端通道数达到 4096 | 减少并发握手或缩短 TTL |

解密失败时，先检查这三件事：

1. `info` 字符串是否完全一致（`keel/payload/v1 request`，中间一个空格）
2. AAD 里的 URL 是**完整 request URI**，包含 query string
3. `Authorization` 头在 AAD 里是**原样字符串**，包括 `Bearer ` 前缀

## 与授权、审计的关系

payload 中间件挂在鉴权之前：

```text
RequestID → Trace → RequestLogger → audit.Middleware → Recovery → CORS
  → Cache-Control
  → payload.Middleware
  → RequireAuth
  → authz.Middleware
  → 业务 handler
```

顺序有原因：

- **在鉴权前**：解密后的 `Authorization` 头才能被 `RequireAuth` 读取
- **在审计后**：`audit.Middleware` 记录的是外层 `status_code` 与耗时，
  含解密开销，这才是用户真实感受到的延迟
- **在 Recovery 后**：解密过程的 panic 会被 Recovery 捕获，不会打挂进程

审计日志里 `route_path` 是路由模板，不含任何密文或明文 body。
Keel 不记录请求体内容——即使有 payload 加密，审计表也不该存业务数据。

## 相关页面

- 会话与 Token 如何在密文里传输：[认证：为什么不用 JWT](/keel/guide/auth/)
- 下载票据的授权模型：`/keel/guide/add-module/` 中的 API 注册说明
- LB 与 nginx 配置：[部署与运维](/keel/guide/deploy/)
