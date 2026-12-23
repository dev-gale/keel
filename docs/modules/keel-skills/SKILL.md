---
name: keel-skills
description: 新增运行时官方技能、调整 SKILL.md 解析和列表详情接口，或排查 Agent Skills 页面显示异常时使用。
---
# 维护运行时技能目录

先区分产品读取的 `skills/<name>/SKILL.md` 与开发助手使用的 `docs/modules/`。不要把本地开发指令误发布到产品。
`server/internal/app/aiintegration.go` 的 `skillsDirectory` 优先读 `KEEL_SKILLS_DIR`；从服务模块运行且满足目录检查时取 `../skills`，否则取 `skills`。

## 文件和接口契约
- `server/internal/modules/aiintegration/skills.go` 的 `SkillName.Validate` 要求 `^[a-z0-9-]+$`。保留 `os.OpenRoot` 和 `readSkill` 的普通文件检查。
- `parseSkill` 解析以 `---` 包围的 YAML，`name` 必须等于目录名，`description` 去空白后非空。详情的 `content` 包含完整原文和头部。
- `Skills.List` 跳过非法目录名及缺失文件，但匹配目录中的解析错误会导致整个列表失败。
- `GET /api/v1/skills` 与 `GET /api/v1/skills/:name` 走受保护路由；摘要也会出现在公开的 `/llms.txt`，不要写入敏感信息。

## 变更步骤
1. 先核对运行目录、名称大小写和头部，再检查 `Skills.Get` 对无效名称与文件不存在的不同处理。
2. 对齐 `frontend/src/services/ai/skills.ts` 的 `listSkills` 返回 `{ items }` 和 `getSkill` 返回 `Skill`，保留名称编码与 `signal`。
3. 在 `frontend/src/pages/ai/skills/index.tsx` 的 `Skills` 分开处理列表和详情错误。切换条目时取消旧请求，把 `skill.content` 交给同目录 `Markdown.tsx` 渲染。
4. 改摘要或正文结构时同步检查 MCP 的 `list_skills`、`get_skill` 消费方。

## 最小验证
执行 `go -C server test ./internal/modules/aiintegration -run 'TestParseSkill|TestSkillsRejectTraversal'`。
修改展示时再执行 `npm --prefix frontend run typecheck`，确认快速切换条目不会显示上次详情。

关联技能：[keel-llms](../keel-llms/SKILL.md)、[keel-mcp](../keel-mcp/SKILL.md)。
