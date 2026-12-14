#!/bin/bash
set -euo pipefail

input=$(cat)
[ -z "${input//[[:space:]]/}" ] && input="{}"

# Parse all fields in a single jq pass (stdin JSON from agy)
# Append sentinel line so command substitution never strips trailing empty fields.
{
  IFS= read -r CURRENT_DIR_PATH || true
  IFS= read -r MODEL_NAME || true
  IFS= read -r MODEL_EFFORT || true
  IFS= read -r CONTEXT_LEFT || true
  IFS= read -r CYCLE_MODE || true
  IFS= read -r VCS_BRANCH || true
  IFS= read -r VCS_DIRTY || true
  IFS= read -r SANDBOX_ENABLED || true
  IFS= read -r RUNNING_SUBAGENTS || true
  IFS= read -r BG_TASKS || true
  IFS= read -r QUOTA_INFO || true
  IFS= read -r _ || true
} <<< "$(
  printf '%s' "$input" | jq -r '
    (.workspace.current_dir // .cwd // ""),
    (.model.display_name // .model.id // ""),
    (.model.effort // ""),
    (.context_window |
      if .remaining_percentage != null then .remaining_percentage
      elif .used_percentage != null then 100 - .used_percentage
      else null end
      | if . == null then "" else ([0, round] | max | tostring) end),
    (.cycle_mode // ""),
    (.vcs.branch // ""),
    (if .vcs.dirty == true then "true" else "false" end),
    (if .sandbox.enabled == true then "true" else "false" end),
    (if (.subagents | type) == "array" then ([.subagents[] | select(.status == "running")] | length | tostring) else "0" end),
    ((.task_count // 0) | tostring),
    (
      if (.quota | type) == "object" then
        [
          .quota | to_entries[]
          | select((.value.disabled // false) != true and .value.remaining_fraction != null)
          | (.key | sub("^gemini-"; "") | gsub("weekly"; "7d") | gsub("daily"; "1d")) as $label
          | ((.value.remaining_fraction * 100) | round | tostring) as $pct
          | "\($label) \($pct)%"
        ] | join(" ")
      else
        ""
      end
    ),
    "__END__"
  ' 2>/dev/null || printf "\n\n\n\n\n\nfalse\nfalse\n0\n0\n\n__END__\n"
)"

# Directory basename
if [ -n "$CURRENT_DIR_PATH" ]; then
  CURRENT_DIR=$(basename "$CURRENT_DIR_PATH")
  [ "$CURRENT_DIR_PATH" = "$HOME" ] && CURRENT_DIR='~'
else
  CURRENT_DIR="?"
fi

# Git branch (prefer payload, fallback to git without optional locks)
GIT_BRANCH=""
if [ -n "$VCS_BRANCH" ]; then
  if [ "$VCS_DIRTY" = "true" ]; then
    GIT_BRANCH="${VCS_BRANCH}*"
  else
    GIT_BRANCH="$VCS_BRANCH"
  fi
elif [ -n "$CURRENT_DIR_PATH" ]; then
  GIT_BRANCH=$(git --no-optional-locks -C "$CURRENT_DIR_PATH" branch --show-current 2>/dev/null || true)
fi

# Model label (append effort only if not already in display_name)
MODEL_LABEL="${MODEL_NAME:-?}"
if [ -n "$MODEL_EFFORT" ]; then
  shopt -s nocasematch
  if [[ "$MODEL_LABEL" != *"($MODEL_EFFORT)"* && "$MODEL_LABEL" != *"/$MODEL_EFFORT" && "$MODEL_LABEL" != *" $MODEL_EFFORT" ]]; then
    MODEL_LABEL="${MODEL_LABEL} ${MODEL_EFFORT}"
  fi
  shopt -u nocasematch
fi

# ANSI colors (standard 16-color palette, no background colors)
R=$'\033[00m'
GRAY=$'\033[90m'
CYAN=$'\033[01;36m'
GREEN=$'\033[01;32m'
BLUE=$'\033[01;34m'
MAGENTA=$'\033[01;35m'
YELLOW=$'\033[01;33m'
RED=$'\033[01;31m'

OUT="${CYAN}${MODEL_LABEL}${R}"

# Cycle mode badge (omit in default mode)
if [ -n "$CYCLE_MODE" ]; then
  OUT="${OUT} ${YELLOW}(${CYCLE_MODE})${R}"
fi

OUT="${OUT} ${BLUE}${CURRENT_DIR}${R}"
if [ -n "$GIT_BRANCH" ]; then
  OUT="${OUT} ${MAGENTA}${GIT_BRANCH}${R}"
fi

# Keep the low-context warning at 20% remaining.
if [ -n "$CONTEXT_LEFT" ]; then
  CTX_COLOR="$YELLOW"
  if [ "$CONTEXT_LEFT" -le 20 ]; then
    CTX_COLOR="$RED"
  fi
  OUT="${OUT} ${CTX_COLOR}ctx ${CONTEXT_LEFT}%${R}"
fi

# Tap ctxguard statusline cache and optional TTL badge (fail-safe)
if [ -x "$HOME/.local/bin/ctxguard" ]; then
  GUARD_BADGE=$(printf '%s' "$input" | "$HOME/.local/bin/ctxguard" statusline-tap agy 2>/dev/null || true)
  if [ -n "$GUARD_BADGE" ]; then
    BADGE_COLOR="$GRAY"
    case "$GUARD_BADGE" in
      LOCK*|HANDOFF*) BADGE_COLOR="$RED" ;;
      WARN*|DRAIN*) BADGE_COLOR="$YELLOW" ;;
    esac
    OUT="${OUT} ${BADGE_COLOR}[${GUARD_BADGE}]${R}"
  fi
fi

# Quota remaining (if reported)
if [ -n "$QUOTA_INFO" ]; then
  OUT="${OUT} ${GREEN}${QUOTA_INFO}${R}"
fi

# Active subagents / background tasks / sandbox
EXTRAS=""
if [ "${RUNNING_SUBAGENTS:-0}" -gt 0 ]; then
  EXTRAS="${EXTRAS} sub:${RUNNING_SUBAGENTS}"
fi
if [ "${BG_TASKS:-0}" -gt 0 ]; then
  EXTRAS="${EXTRAS} bg:${BG_TASKS}"
fi
if [ "$SANDBOX_ENABLED" = "true" ]; then
  EXTRAS="${EXTRAS} sb"
fi
if [ -n "$EXTRAS" ]; then
  OUT="${OUT}${GRAY}${EXTRAS}${R}"
fi

printf '%s\n' "$OUT"
