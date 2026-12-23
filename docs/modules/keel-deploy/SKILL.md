---
name: keel-deploy
description: 维护 Keel 的本地编排和部署资产维护时使用，定位 compose.yaml 并检查跨模块影响。
---

# 本地编排和部署资产维护

## 入口和契约

打开 `compose.yaml`。核对 postgres、redis、migration、server 的依赖与健康检查，full 使用外部提供的 KEEL_SERVER_IMAGE 和 KEEL_WEB_IMAGE，镜像约定见 docs/deployment-notes.md。代理配置见 deploy/nginx.conf。

## 修改步骤

按 docs/deployment-notes.md 区分迁移和应用连接，核对持久化、就绪与反向代理。官网、站点专用 Nginx 配置与官网部署脚本由独立项目维护，见[发布流程](../../release-workflow.md)。仅向官网提供根目录运行时 skills，不发布开发技能。核对 `docs/release-workflow.md` 的快照排除项，禁止发布 `.agents/`。备份与恢复脚本在 `deploy/`，不是开发依赖。

## 最小验证

在仓库根用隔离的示例变量执行 `docker compose config --quiet` 做静态校验，未得到单独授权时不得部署。

按需阅读：[ops](../keel-ops/SKILL.md)、[config](../keel-config/SKILL.md)、[backup](../keel-backup/SKILL.md)。
