# 发布与分支工作流

> 适用于 GitHub 公开仓库 <https://github.com/dev-gale/keel>。
> 内部开发仓库（gitee）保留完整历史；**GitHub 只接收脱敏快照**，见第 4 节。

## 1. 常驻分支

| 分支 | 用途 | 保护 |
| --- | --- | --- |
| `main` | 稳定发布线，只接受来自 `release/*` 或 `hotfix/*` 的合并 | 禁止强推/删除 |
| `develop` | 日常开发集成分支，功能合并到此 | 禁止强推/删除 |
| `release/<major>.<minor>` | 各版本发布分支（如 `release/0.3`），从 `develop` 切出，只收 bugfix | 禁止强推/删除 |
| `feature/<topic>` | 功能分支，从 `develop` 切出，完成后 PR 回 `develop` | — |
| `hotfix/<topic>` | 紧急修复，从 `main` 切出，修完同时合并回 `main` 与 `develop` | — |

## 2. 标准流程

```
feature/xxx ──PR──▶ develop ──(冻结)──▶ release/0.3 ──(验收)──▶ main ──▶ tag v0.3.x + Release
                                        ▲                              │
hotfix/yyy ─────────────────────────────┴──────────────────────────────┘（同时回 develop）
```

### 2.1 日常功能

```bash
git switch develop && git pull
git switch -c feature/菜单图标
# ... 开发、自测 ...
git push -u origin feature/菜单图标
gh pr create --base develop --title "fix(web): 顶栏弹出二级菜单显示图标"
```

### 2.2 开新版本

```bash
git switch develop && git pull
git switch -c release/0.4
git push -u origin release/0.4
# 只接收修复，不再加功能
```

### 2.3 发布

```bash
# 1) release 分支验收通过后合并进 main
gh pr create --base main --head release/0.4 --title "chore(release): 0.4.0"
# 2) 打 tag（annotated）并推送
git switch main && git pull
git tag -a v0.4.0 -m "Keel 0.4.0"
git push origin v0.4.0
# 3) 生成 Release
gh release create v0.4.0 --title "Keel 0.4.0" --notes-file docs/releases/v0.4.0.md
# 4) 回落
gh pr create --base develop --head main --title "chore: 0.4.0 回合并 develop"
```

### 2.4 紧急修复

```bash
git switch main && git pull
git switch -c hotfix/登录竞态
# ... 修复 ...
gh pr create --base main --title "fix(auth): 登录竞态"
# 合并后必须回灌 develop，否则下个版本会重新引入
gh pr create --base develop --head main --title "chore: 回合并 hotfix"
```

## 3. 版本号

语义化版本 `MAJOR.MINOR.PATCH`，与 `frontend/package.json` 的 `version` 保持一致：

- `MAJOR`：不兼容的接口/配置/迁移变更（如破坏性 DDL）
- `MINOR`：向后兼容的新功能（新菜单、新 API、新迁移）
- `PATCH`：向后兼容的缺陷修复

每个 `vX.Y.Z` tag 必须对应一个 GitHub Release，Release notes 写：
1. 功能变更；2. 升级注意（新迁移编号、环境变量变化）；3. 安全相关（如有）。

## 4. 公开仓库同步（重要）

内部仓库的历史里存在早期明文口令，**绝不能直接 push 到 GitHub**。做法是维护一个
**独立的发布仓** `~/code/keel-publish`：它只有脱敏内容，但拥有**连续的提交历史**。

```bash
# 首次：从当前线上快照建立发布仓（只做一次）
gh repo clone dev-gale/keel ~/code/keel-publish     # 或 cp -R 现有快照

# 每次发布：
rsync -a --delete \
  --exclude='.git' --exclude='node_modules' --exclude='frontend/dist' \
  --exclude='frontend/src/.umi*' --exclude='frontend/.umi*' \
  --exclude='plugins' --exclude='scripts/agents' \
  --exclude='tmp' --exclude='backups' --exclude='bak' --exclude='reference' \
  --exclude='*.zip' --exclude='.env' --exclude='.env.*' \
  --exclude='.github/' \
  ~/code/keel/ ~/code/keel-publish/
cp ~/code/keel/.env.example ~/code/keel-publish/.env.example

cd ~/code/keel-publish
git diff --stat                 # 先看清楚要发布什么
git add -A
git commit -m "feat: 本次变更摘要"
git push origin develop
```

**关键规则**

- 发布仓的 `.git` 属于发布线，**不要**用 `git init` 重建——那会产生孤儿提交，
  丢掉历史，也让 tag 之间失去祖先关系。
- `.github/` 必须排除：OAuth token 缺 `workflow` scope 时，任何包含
  `.github/workflows/*` 的推送都会被拒绝
  （`refusing to allow an OAuth App to create or update workflow ...`）。
  待授权后再单独补。
- 推送被拒时用 `git push --porcelain` 看真实原因——普通 stderr 在部分环境下会被吞掉，
  只看到一句 "failed to push some refs"。
- 需要覆盖 `main` 前，先临时解除保护：
  `gh api -X DELETE repos/dev-gale/keel/branches/main/protection` → 推送 → 重新保护。

### 4.1 同步前检查清单

```bash
# 1) 无明文口令
grep -rniE "(password|secret|token)\s*[:=]\s*[\"'][^\"']{6,}" /tmp/keel-export/configs /tmp/keel-export/.env.example
# 2) 无内部地址
grep -rnE "cheyiai|vaingo|gitee\.com|192\.168\.|10\.0\." /tmp/keel-export --exclude-dir=.git
# 3) 旧项目名
grep -rni "project-a" /tmp/keel-export --exclude-dir=.git
# 4) 冒烟
cd /tmp/keel-export && go build ./server/... && cd frontend && npm ci && npm run typecheck
```

## 5. 当前状态（2026-12-01）

| 项 | 值 |
| --- | --- |
| 常驻分支 | `main`、`develop`、`release/0.4` |
| 已发布 | `v0.4.0`（最新，单实例基线）、`v0.3.1`、`v0.3.0`，均有 GitHub Release |
| 后端迁移 | 仅 `000016_single_instance_baseline`（后续从 `000017` 起；`000001–000015` 由旧 tag 保留） |
| 发布仓 | `~/code/keel-publish`（脱敏内容 + 连续历史，`main`/`develop` 受保护） |
| 待补 | `.github/`（workflow 需 `workflow` scope；Issue/PR 模板可直接加） |

## 6. 官网（website/）

`website/` 是独立的 Astro 7.4 + Starlight 0.43 项目，与 `frontend/`（Umi 应用）完全隔离：
独立的 `package.json` 与 `node_modules`，`.gitignore` / `.dockerignore` 已排除。

```bash
cd website
npm install
npm run dev       # http://localhost:4321/keel/
npm run build     # 产出 dist/
```

内容结构：`src/content/docs/guide/`（框架指南 12 页）、`src/content/docs/docs/`（参考文档 11 页）、
`src/pages/index.astro`（首页）、`src/pages/preview.astro`（界面预览）。

部署：`.github/workflows/pages.yml` 在 `website/**` 变更时构建并发布到 GitHub Pages。
**注意**：该 workflow 与 `ci.yml` 一样需要 token 具备 `workflow` scope 才能推送；
缺 scope 时需从快照中排除 `.github/`。
