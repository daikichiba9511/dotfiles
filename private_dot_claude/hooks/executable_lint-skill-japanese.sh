#!/bin/bash
# PostToolUse (Write|Edit): lint Japanese prose in skill Markdown and return warn-level findings to the agent.
set -euo pipefail

file=$(jq -r '.tool_input.file_path // .tool_response.filePath // empty')
[[ -n "$file" && "$file" == *.md && -f "$file" ]] || exit 0
case "$file" in
  "$HOME"/dotfiles/private_dot_agents/skills/*|"$HOME"/.agents/skills/*|"$HOME"/.claude/skills/*) ;;
  *) exit 0 ;;
esac

# English-written skills are outside the Japanese writing rules.
ja_chars=$(perl -CSD -ne '$c += () = /[\x{3040}-\x{30FF}\x{4E00}-\x{9FFF}]/g; END { print $c+0 }' "$file")
(( ja_chars >= 100 )) || exit 0

lint="$HOME/.agents/skills/japanese-tech-generation/scripts/jp-readability.ts"
[[ -f "$lint" ]] || exit 0

warns=$(bun "$lint" lint "$file" 2>/dev/null | awk '/^L[0-9]+ \[warn\]/{print; keep=1; next} keep && /^  >/{print; keep=0; next} {keep=0}')
[[ -n "$warns" ]] || exit 0

jq -n --arg file "$file" --arg warns "$warns" '{
  hookSpecificOutput: {
    hookEventName: "PostToolUse",
    additionalContext: ("スキルの日本語に lint の warn がある（" + $file + "）。規則の例外（出力形式のラベル、正式な名称）に当たらないものは直す。\n" + $warns)
  }
}'
