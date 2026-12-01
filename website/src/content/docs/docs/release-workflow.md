---
title: 发布与分支
description: 分支模型、版本号规则、发布流程与公开仓库快照同步方法
---

Keel 采用「常驻分支 + 发布分支 + 标签」的轻量模型。日常开发在 `develop` 汇聚，发版时切 `release/*` 冻结，验收后合入 `main` 并打标签。

## 常驻分支

| 分支 | 用途 | 保护 |
| --- | --- | --- |
| `main` | 稳定发布线，只接受来自 `release/*` 或 `hotfix/*` 的合并 | 禁止强推与删除 |
| `develop` | 日常集成分支，功能合并到此 | 禁止强推与删除 |
| `release/<major>.<minor>` | 版本发布分支（如 `release/0.3`），从 `develop` 切出，只收修复 | 禁止强推与删除 |
| `feature/<topic>` | 功能分支，从 `develop` 切出，PR 回 `develop` | — |
| `hotfix/<topic>` | 紧急修复，从 `main` 切出，修完同时合回 `main` 与 `develop` | — |

## 流程总览

```text
feature/xxx --PR--> develop --冻结--> release/0.3 --验收--> main --> tag v0.3.x + Release
                                                              |
hotfix/yyy --------------------------------------------------> + 同时回 develop
```

### 日常功能

```bash
git switch develop && git pull
git switch -c feature/menu-icon
# 开发、自测
git push -u origin feature/menu-icon
gh pr create --base develop --title "fix(web): 顶栏弹出二级菜单显示图标"
```

提交信息格式 `<type>(<scope>): <summary>`，例如 `fix(server): 修复会话撤销竞态`。一个提交只做一件事。

### 开启新版本

```bash
git switch develop && git pull
git switch -c release/0.4
git push -u origin release/0.4
# 此后只接收修复，不再加功能
```

### 发布

```bash
# 1) 验收通过后合入 main
gh pr create --base main --head release/0.4 --title "chore(release): 0.4.0"

# 2) 打 annotated tag 并推送
git switch main && git pull
git tag -a v0.4.0 -m "Keel 0.4.0"
git push origin v0.4.0

# 3) 生成 Release
gh release create v0.4.0 --title "Keel 0.4.0" --notes-file docs/releases/v0.4.0.md

# 4) 回灌 develop，避免下个版本重新引入旧问题
gh pr create --base develop --head main --title "chore: 0.4.0 回合并 develop"
```

### 紧急修复

```bash
git switch main && git pull
git switch -c hotfix/login-race
# 修复并验证
gh pr create --base main --title "fix(auth): 登录竞态"
# 合并后必须回灌 develop
gh pr create --base develop --head main --title "chore: 回合并 hotfix"
```

hotfix 不回灌 `develop` 的话，下个版本会重新引入同一个缺陷。

## 版本号规则

语义化版本 `MAJOR.MINOR.PATCH`，与 `frontend/package.json` 的 `version` 保持一致。

| 位 | 触发条件 |
| --- | --- |
| `MAJOR` | 不兼容的接口、配置或迁移变更（破坏性 DDL、删除端点） |
| `MINOR` | 向后兼容的新功能（新菜单、新 API、新迁移） |
| `PATCH` | 向后兼容的缺陷修复 |

每个 `vX.Y.Z` 标签必须对应一个 GitHub Release，notes 写三部分：

1. 功能变更；
2. 升级注意——新迁移编号、环境变量增删、行为变更；
3. 安全相关修复（如有，避免细节但仍要点明受影响版本）。

发版前检查清单：

- `frontend/package.json` 的 `version` 已同步；
- `CHANGELOG.md` 已补一条记录，含「新增 / 变更 / 修复 / 升级注意」；
- 若有新迁移，已在全新库与旧库升级两条路径上都验证过；
- `./scripts/check.sh` 全绿。

## 公开仓库快照同步

内部开发历史中存在早期明文口令等不应公开的内容，因此不能直接把开发仓库的完整历史推送到公开仓库。做法是维护一个**独立的发布仓**：内容是脱敏快照，但提交历史连续。

### 建立发布仓（仅首次）

```bash
gh repo clone dev-gale/keel ~/code/keel-publish
```

发布仓的 `.git` 属于发布线，**不要**用 `git init` 重建——那会产生孤儿提交，丢掉历史并让标签之间失去祖先关系。

### 每次发布

用 `rsync` 把工作副本同步到发布仓，排除敏感与生成物：

```bash
rsync -a --delete \
  --exclude='.git' --exclude='node_modules' --exclude='frontend/dist' \
  --exclude='frontend/.umi*' --exclude='frontend/src/.umi*' \
  --exclude='plugins' --exclude='scripts/agents' \
  --exclude='tmp' --exclude='backups' --exclude='bak' --exclude='reference' \
  --exclude='*.zip' --exclude='.env' --exclude='.env.*' \
  --exclude='.github/' \
  ~/code/keel/ ~/code/keel-publish/

cp ~/code/keel/.env.example ~/code/keel-publish/.env.example
```

`--exclude='.github/'` 是必要的：OAuth token 缺少 `workflow` scope 时，任何包含 `.github/workflows/*` 的推送都会被拒绝，报 `refusing to allow an OAuth App to create or update workflow ...`。待授权后再单独补上。

随后提交并推送：

```bash
cd ~/code/keel-publish
git diff --stat        # 先确认要发布的内容
git add -A
git commit -m "feat: 本次变更摘要"
git push origin develop
```

推送被拒时用 `git push --porcelain` 看真实原因——普通 stderr 在部分环境下会被吞掉，只看到一句 `failed to push some refs`。需要覆盖受保护的 `main` 前，先临时解除保护，推送后重新加上：

```bash
gh api -X DELETE repos/dev-gale/keel/branches/main/protection
# 推送
gh api -X POST repos/dev-gale/keel/branches/main/protection --input protection.json
```

### 同步前检查

推送前必须确认快照里没有敏感内容与内部信息：

```bash
# 1) 无明文口令：password/secret/token 赋值处应为空或占位符
grep -rniE '(password|secret|token)[[:space:]]*[:=][[:space:]]*["'"'"'][^"'"'"']{6,}' \
  configs .env.example

# 2) 无内部地址与内部仓库地址
grep -rniE '(10\.[0-9]+\.|172\.(1[6-9]|2[0-9]|3[01])\.)' . --exclude-dir=.git

# 3) 无内部计划文档
ls docs/

# 4) 构建冒烟
go build ./server/... && cd frontend && npm ci && npm run typecheck
```

第 3 步要人工确认 `docs/` 下只有面向外部的文档，内部计划类文档不应进入快照。第 1 步的输出应全部为空值或 `CHANGE_ME` 形式的占位符。

## 当前状态

| 项 | 值 |
| --- | --- |
| 常驻分支 | `main`、`develop`、`release/0.3` |
| 已发布 | `v0.3.1`、`v0.3.0`（首个开源版本），均有 GitHub Release |
| 后端迁移 | `000001`–`000015` |
| 前端版本 | `0.3.1` |
| 待补 | `.github/`（workflow 需 `workflow` scope；Issue/PR 模板可直接添加） |

相关页面：[数据库迁移](/keel/docs/migrations/)、[更新日志](/keel/docs/changelog/)、[脚本与命令](/keel/docs/scripts/)。
