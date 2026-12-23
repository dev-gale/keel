---
name: keel-llms
description: 修改公开 llms.txt 的接口分组、文档和技能摘要，或排查管理端预览、复制及内容类型异常时使用。
---
# 维护公开的 llms.txt

区分 `frontend/config/routes.ai.ts` 中受保护的 `/ai/llms-txt` 预览页和匿名可读的 `GET /llms.txt`。页面权限不限制公开文件的读者。

## 生成与读取契约
- `server/internal/app/aiintegration.go` 的 `registerLLMs` 读取启用且未删除的 API 元数据，将方法、路径、分组和名称传给 `RegisterLLMs`。
- `server/internal/modules/aiintegration/llmstxt.go` 按方法加路径关联元数据。每次请求用 `router.Routes()` 和 `Skills.List` 生成文本；技能读取失败记录警告，仍返回文本。
- `frontend/src/services/ai/llms-txt.ts` 的 `getLLMsTxt` 用 `credentials: 'omit'` 直接请求，要求响应成功且类型以 `text/plain` 开头，不走加密 JSON 请求层。

## 变更步骤
1. 修改 `renderLLMs` 时区分固定文档段落和动态接口清单。动态部分只收录 `/api/v1/` 下非 `/api/v1/auth/` 的路由。
2. 接口缺失先查真实路由，分组错误再查元数据。保留默认的“其他”组以及分组、组内条目的排序。
3. 只公开技能名称和压平空白的描述，不输出正文、真实令牌或内部凭据。新增条目前评估匿名披露范围。
4. 在 `frontend/src/pages/ai/llms-txt/index.tsx` 的 `LLMsTxt` 同步标题识别、超时取消与复制逻辑；不要把代理返回的 HTML 当作成功文本。

## 最小验证
执行 `go -C server test ./internal/modules/aiintegration -run '^TestRenderLLMs$'`。
修改预览时补跑 `npm --prefix frontend run typecheck`，检查复制内容与原文一致。

关联技能：[keel-skills](../keel-skills/SKILL.md)、[keel-mcp](../keel-mcp/SKILL.md)。
