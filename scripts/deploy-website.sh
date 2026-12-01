#!/usr/bin/env bash
# 部署 Keel 官网到 keel.sorks.cn（本地构建 + rsync 推送）。
# 用法：scripts/deploy-website.sh [user@host]
#   默认 host 必须在下方 HOST 变量或参数中提供；本机需已配置该 host 的 SSH 免密登录。
#   服务器需已按 deploy/nginx/keel.sorks.cn.conf 配置 nginx 与 Let's Encrypt。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HOST="${1:-${KEEL_SITE_HOST:-}}"
[ -n "$HOST" ] || { echo "用法: $0 root@<server-ip>（或设置 KEEL_SITE_HOST）" >&2; exit 2; }

SITE_DIR="${KEEL_SITE_DIR:-/var/www/keel}"

echo "== 构建官网"
(cd "$ROOT/website" && npm run build)

echo "== 推送 dist 到 $HOST:$SITE_DIR/dist"
rsync -az --delete "$ROOT/website/dist/" "$HOST:$SITE_DIR/dist/"

echo "== 推送 skills 到 $HOST:$SITE_DIR/skills"
rsync -az --delete --exclude '*.go' "$ROOT/skills/" "$HOST:$SITE_DIR/skills/"

echo "== 校验远端 nginx 配置并重载"
ssh "$HOST" 'nginx -t && systemctl reload nginx'

echo "完成：https://keel.sorks.cn/"
