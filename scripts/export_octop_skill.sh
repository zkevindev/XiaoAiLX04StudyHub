#!/usr/bin/env bash
# Package the Octop WeChat Skill into dist/octop-studyhub-wechat.zip for easy import.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SKILL_PARENT="$ROOT/.agents/skills"
OUT_ZIP="$ROOT/dist/octop-studyhub-wechat.zip"

mkdir -p "$ROOT/dist"
rm -f "$OUT_ZIP"
(
  cd "$SKILL_PARENT"
  zip -q "$OUT_ZIP" \
    octop-studyhub-wechat/SKILL.md \
    octop-studyhub-wechat/config.env.example \
    octop-studyhub-wechat/scripts/studyhub_bot.sh
)
ls -lh "$OUT_ZIP"
echo "Packaged Octop skill: $OUT_ZIP"
