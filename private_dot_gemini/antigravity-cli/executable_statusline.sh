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
  IFS= read -r CONTEXT_USED || true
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
    (if .context_window.used_percentage != null then (.context_window.used_percentage | tostring) else "" end),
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
          | (.key | gsub("^gemini-"; "") | gsub("weekly"; "wk") | gsub("daily"; "day")) as $label
          | ((.value.remaining_fraction * 100) | round | tostring) as $pct
          | "\($label):\($pct)%"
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
else
  CURRENT_DIR="?"
fi

# User and Host
USER_NAME=$(whoami)
HOST_NAME=$(hostname -s)

# Git branch (prefer payload, fallback to git without optional locks)
GIT_BRANCH=""
if [ -n "$VCS_BRANCH" ]; then
  if [ "$VCS_DIRTY" = "true" ]; then
    GIT_BRANCH=" (${VCS_BRANCH}*)"
  else
    GIT_BRANCH=" (${VCS_BRANCH})"
  fi
elif [ -n "$CURRENT_DIR_PATH" ] && [ -d "$CURRENT_DIR_PATH" ] && git -C "$CURRENT_DIR_PATH" rev-parse --git-dir >/dev/null 2>&1; then
  BRANCH=$(git -C "$CURRENT_DIR_PATH" --no-optional-locks branch --show-current 2>/dev/null || true)
  [ -n "$BRANCH" ] && GIT_BRANCH=" (${BRANCH})"
fi

# Model label (append effort only if not already in display_name)
MODEL_LABEL="${MODEL_NAME:-?}"
if [ -n "$MODEL_EFFORT" ]; then
  shopt -s nocasematch
  if [[ "$MODEL_LABEL" != *"($MODEL_EFFORT)"* && "$MODEL_LABEL" != *"/$MODEL_EFFORT"* ]]; then
    MODEL_LABEL="${MODEL_LABEL}/${MODEL_EFFORT}"
  fi
  shopt -u nocasematch
fi

# ANSI colors (standard 16-color palette, no background colors)
R="\033[00m"
GRAY="\033[90m"
CYAN="\033[01;36m"
GREEN="\033[01;32m"
BLUE="\033[01;34m"
MAGENTA="\033[01;35m"
YELLOW="\033[01;33m"
RED="\033[01;31m"

OUT="${CYAN}[${MODEL_LABEL}]${R}"

# Cycle mode badge (omit in default mode)
if [ -n "$CYCLE_MODE" ]; then
  OUT="${OUT} ${YELLOW}(${CYCLE_MODE})${R}"
fi

# user@host:dir (branch)
OUT="${OUT} ${GREEN}${USER_NAME}@${HOST_NAME}${R}${GRAY}:${R}${BLUE}${CURRENT_DIR}${R}"
if [ -n "$GIT_BRANCH" ]; then
  OUT="${OUT}${MAGENTA}${GIT_BRANCH}${R}"
fi

# Context usage percentage
if [ -n "$CONTEXT_USED" ]; then
  CTX_INT=$(LC_NUMERIC=C printf "%.0f" "$CONTEXT_USED")
  CTX_COLOR="$YELLOW"
  if [ "$CTX_INT" -ge 80 ]; then
    CTX_COLOR="$RED"
  fi
  OUT="${OUT} ${GRAY}|${R} ${CTX_COLOR}ctx:${CTX_INT}%${R}"
fi

# Tap ctxguard statusline cache and optional TTL badge (fail-safe)
if [ -x "$HOME/.local/bin/ctxguard" ]; then
  GUARD_BADGE=$(printf '%s' "$input" | "$HOME/.local/bin/ctxguard" statusline-tap agy 2>/dev/null || true)
  if [ -n "$GUARD_BADGE" ]; then
    BADGE_COLOR="$GRAY"
    case "$GUARD_BADGE" in
      LOCK*) BADGE_COLOR="$RED" ;;
      WARN*) BADGE_COLOR="$YELLOW" ;;
    esac
    OUT="${OUT} ${BADGE_COLOR}[${GUARD_BADGE}]${R}"
  fi
fi

# Quota remaining (if reported)
if [ -n "$QUOTA_INFO" ]; then
  OUT="${OUT} ${GRAY}|${R} ${GREEN}${QUOTA_INFO}${R}"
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
  OUT="${OUT} ${GRAY}|${EXTRAS}${R}"
fi

printf "%b\n" "$OUT"
