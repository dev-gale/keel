---
title: 更新日志
description: 单实例基线的部署注意事项，以及历史发布记录入口。
---

## 0.4.0 · 单实例基线

0.4.0 使用 `000016_single_instance_baseline`，首次部署需要**新空数据库**以及独立的 Redis 和上传存储。不要将新版指向旧库；新版不支持旧库原地升级。迁移在 API 启动前独立执行，API 不持有 DDL 凭据。

- 新安装：[快速开始](/keel/guide/getting-started/)
- 角色权限与发布顺序：[数据库迁移](/keel/docs/migrations/)
- 完整变更：[CHANGELOG](https://github.com/dev-gale/keel/blob/main/CHANGELOG.md)

## 历史发布

历史版本的功能、配置和升级说明保留在对应的 [Git 标签](https://github.com/dev-gale/keel/tags) 与 [GitHub Releases](https://github.com/dev-gale/keel/releases)，不适用于当前安装流程。
