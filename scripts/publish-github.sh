#!/bin/sh
# 从当前工作树导出干净快照并推送到 GitHub（单初始提交，不含历史）。
# 用法：OWNER=<github-user> scripts/publish-github.sh [--dry-run]
set -eu
: "${OWNER:?set OWNER to the GitHub account/org}"
DRY=${1:-}

cd "$(dirname "$0")/.."
OUT=/tmp/keel-export
rm -rf "$OUT"
mkdir -p "$OUT"

# 干净文件集：排除内部工具/数据/构建产物
rsync -a \
  --exclude='.git' --exclude='node_modules' --exclude='frontend/dist' \
  --exclude='frontend/src/.umi*' --exclude='plugins' --exclude='scripts/agents' \
  --exclude='tmp' --exclude='backups' --exclude='bak' --exclude='reference' \
  --exclude='*.zip' --exclude='.env' --exclude='.env.local' --exclude='.env.*.local' \
  ./ "$OUT"/

# 已确定 owner：替换占位
grep -rl "dev-gale" "$OUT" | while read -r f; do
  sed -i '' "s/dev-gale/$OWNER/g" "$f"
done

cd "$OUT"
git init -q -b main
git add -A
git commit -q -m "Keel v0.1.0 — AI-native admin console (initial public release)"
echo "EXPORT_READY $OUT ($(git rev-parse --short HEAD))"

if [ "$DRY" = "--dry-run" ]; then
  exit 0
fi
gh repo create "$OWNER/keel" --public --source=. --remote=github --push --description "AI-native Go + Ant Design admin console: DDD, opaque dual-token auth, Casbin RBAC, payload encryption, unified audit logs, MCP/Skills/llms.txt."
