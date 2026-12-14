#!/bin/bash
set -euo pipefail

input=$(cat)
[ -z "${input//[[:space:]]/}" ] && input="{}"

{
    IFS= read -r cwd
    IFS= read -r model
    IFS= read -r effort
    IFS= read -r remaining
    IFS= read -r limits
} < <(jq -r '
    def left:
        if .remaining_percentage != null then .remaining_percentage
        elif .used_percentage != null then 100 - .used_percentage
        else null end
        | if . == null then "" else ([0, round] | max | tostring) end;
    (.workspace.current_dir // .cwd // ""),
    (.model.display_name // .model.id // "?"),
    (.effort.level // ""),
    (.context_window | left),
    ([
        (.rate_limits.five_hour | left | select(. != "") | "5h " + . + "%"),
        (.rate_limits.seven_day | left | select(. != "") | "7d " + . + "%")
    ] | join(" "))
' <<< "$input")

effort=${effort:-${CLAUDE_CODE_EFFORT_LEVEL:-}}
if [ -n "$effort" ]; then
    shopt -s nocasematch
    if [[ "$model" != *"($effort)"* && "$model" != *"/$effort" && "$model" != *" $effort" ]]; then
        model="$model $effort"
    fi
    shopt -u nocasematch
fi

printf '\033[1;36m%s\033[0m' "$model"
if [ -n "$cwd" ]; then
    directory=$(basename "$cwd")
    [ "$cwd" = "$HOME" ] && directory='~'
    printf ' \033[1;34m%s\033[0m' "$directory"
    branch=$(git --no-optional-locks -C "$cwd" branch --show-current 2>/dev/null || true)
    if [ -n "$branch" ]; then
        printf ' \033[1;35m%s\033[0m' "$branch"
    fi
fi
if [ -n "$remaining" ]; then
    color=33
    [ "$remaining" -le 20 ] && color=31
    printf ' \033[1;%smctx %s%%\033[0m' "$color" "$remaining"
fi

if [ -x "$HOME/.local/bin/ctxguard" ]; then
    badge=$(printf '%s' "$input" | "$HOME/.local/bin/ctxguard" statusline-tap claude 2>/dev/null || true)
    if [ -n "$badge" ]; then
        case "$badge" in
            LOCK*|HANDOFF*) color=31 ;;
            WARN*|DRAIN*) color=33 ;;
            *) color=90 ;;
        esac
        printf ' \033[%sm[%s]\033[0m' "$color" "$badge"
    fi
fi
if [ -n "$limits" ]; then
    printf ' \033[1;32m%s\033[0m' "$limits"
fi
printf '\n'
