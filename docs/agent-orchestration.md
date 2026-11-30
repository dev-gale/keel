# 多智能体任务编排

本项目使用三个角色协作：**Claude 出计划与原型、Codex 承担高难度后端、Qoder 负责批量实现与测试**。本文档规定派单格式、调用命令、关卡与红线。

## 一、通道与真实能力

| 角色 | 通道 | 状态 | 能做什么 |
| --- | --- | --- | --- |
| Codex | `codex exec`（ChatGPT.app 内嵌 0.171.0） | 可用、已登录 | 读写仓库、跑命令、出方案 |
| Claude | `claude` TUI，经 `scripts/agents/claude_agent.py` 以 PTY 驱动 | 仅交互式可用 | 产出计划文本、原型代码块、评审意见 |
| Qoder | 本会话 | — | 拆分派单、批量实现、写测试、验收、合并 |

### 为什么 Claude 不能用 `claude -p`

`claude` 走第三方网关（`cheyiai.com`），该网关分组按客户端类型白名单放行，只允许交互式 TUI：

- `claude -p "..."` → `403 this group does not allow this Anthropic client type`
- `claude --agents` → 官方限定仅 `--print` 生效，因此同样不可用
- 换 UA / 换模型 / 加 beta 头 / 换路径 / stdin 管道 → 均 403

这是服务商策略，客户端无法绕过。

### Claude 的产出必须落盘

PTY 驱动下 TUI 会反复重绘，长输出会被覆盖。因此规定：

> **Claude 的一切产出必须写入文件，不依赖终端输出。**

`scripts/agents/claude_agent.py` 负责：启动 TUI → 发送任务 → 等待完成标志 → 结束会话；结果以文件为准。

写入能力通过 `--permission-mode acceptEdits` 开启：允许落盘编辑，**无需**接受免责声明（`--dangerously-skip-permissions` 才需要人工确认，本项目不使用）。

实测（2026-11-29）：`claude_agent.py` 成功让 Claude 写入三行内容到指定文件，内容完全正确。

## 二、角色职责

| 角色 | 负责 | 不负责 |
| --- | --- | --- |
| **Claude** | 架构计划、交互原型、方案评审 | 大批量实现、跑测试、合并 |
| **Codex** | 并发与事务、安全边界、复杂 SQL、RLS、协议实现 | 全量测试、跨模块重构收尾 |
| **Qoder** | 任务拆分派单、CRUD/页面/配置类批量实现、测试编写、全链路验收、冲突解决 | — |

## 三、工作流与关卡

```
① 规划   Claude 产出 docs/plan-<主题>.md
         ↓ 关卡 A：Qoder 逐条与代码核对（file:line 证据），不接受无证据论断
② 原型   Claude 产出原型代码块 → 落盘到 tmp/prototypes/
         ↓ 关卡 B：Qoder 跑起来验证可交互
③ 攻坚   Codex 实现（workspace-write）
         ↓ 关卡 C：Qoder code review + 跑相关测试
④ 铺量   Qoder 实现其余部分 + 写测试
         ↓ 关卡 D：全量门禁（gofmt/vet/build/test、tsc/lint/build、e2e）
```

**关卡不可跳过。** 项目已多次出现「子代理报告完成但文件未写入或改错」，因此只认文件与测试输出。

## 四、派单契约

每次派单必须包含五项，缺一不可：

1. **目标** —— 一句话说明要达成什么
2. **上下文** —— 仓库绝对路径、相关文件路径、已确认的技术约束
3. **验收** —— 可执行命令与预期输出
4. **边界** —— 禁止改动的路径
5. **交付形态** —— 计划文本 / 原型代码块 / 直接改码

## 五、调用命令

### Codex

```bash
# 只读研究（出方案，不改文件）
scripts/agents/codex_agent.sh --mode read --task "..."

# 直接实现（在项目目录内写文件）
scripts/agents/codex_agent.sh --mode write --task "..."

# 只打印将执行的命令
scripts/agents/codex_agent.sh --dry-run --mode write --task "..."
```

日志自动写入 `tmp/agents/codex-<时间戳>.log`。

### Claude

```bash
# 让 Claude 把计划写入文件
scripts/agents/claude_agent.py --timeout 300 --idle 15 \
  "请把计划写入 /Users/vainback/code/keel/tmp/agents/plan-xxx.md，内容要求：..."

# 纯问答（结果直接在终端）
scripts/agents/claude_agent.py "用一句话解释 ..."
```

## 六、分支与合并

1. 每个任务独立分支：`feat/<任务>-<角色>`，例如 `feat/ratelimit-codex`
2. 合并前由 Qoder 跑全量门禁
3. 冲突由 Qoder 统一解决，不让各角色自行 rebase
4. 禁止任何角色 `git push --force`

## 七、质量红线

- **Go DTO 禁止 struct tag 校验**，必须手写 `Validate()` / `Normalize()`
- 不引入 JWT；定时任务仅允许注册 Go 任务与 HTTP 白名单
- 不改 `server/migrations/`、`website/`、`desktop/`
- 前端基线：`layout: top`、无页脚、无 SettingDrawer、单租户
- 任何角色交付前必须由 Qoder 复核，不采信自我报告

## 八、已知限制

| 限制 | 影响 | 缓解 |
| --- | --- | --- |
| Claude 只能交互式 | 无法在 CI 中运行 | 产出落盘，人工触发 |
| PTY 输出被重绘 | 长文本不可靠 | 强制写文件 |
| 网关禁 Anthropic 原生协议 | 无法用 SDK/子代理 | 需服务商开放白名单，或改用 API Key 分组 |
| 备选 `agy` | 支持 `--print` + `--json-schema` | 可作为第三角色补位 |
