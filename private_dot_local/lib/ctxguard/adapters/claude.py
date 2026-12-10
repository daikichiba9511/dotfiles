"""Claude Code hooks and statusline adapter."""

from __future__ import annotations

import json
import sys
from typing import Any

from ..core import handle_normalized_event
from ..store import load_session, write_statusline_cache

_EVENT_MAP = {
    "SessionStart": "session_start",
    "UserPromptSubmit": "user_prompt",
    "PreToolUse": "pre_tool",
    "PostToolUse": "post_tool",
    "PreCompact": "pre_compact",
    "Stop": "stop",
}


def run_hook(event_name: str, payload: dict[str, Any]) -> int:
    norm_event = _EVENT_MAP.get(event_name, event_name.lower())
    session_id = str(payload.get("session_id") or "unknown")
    cwd = str(payload.get("cwd") or "")
    transcript_path = payload.get("transcript_path")
    prompt_text = payload.get("prompt") if isinstance(payload.get("prompt"), str) else None
    tool_name = str(payload.get("tool_name") or "")
    tool_input = payload.get("tool_input") if isinstance(payload.get("tool_input"), dict) else {}

    raw_resp = payload.get("tool_response")
    tool_output: dict[str, Any] = {}
    if isinstance(raw_resp, dict):
        tool_output = {
            "exit_code": raw_resp.get("exit_code", raw_resp.get("exitCode", 0)),
            "stderr": raw_resp.get("stderr") or raw_resp.get("error") or "",
        }
    elif isinstance(raw_resp, str):
        tool_output = {"stderr": raw_resp if "error" in raw_resp.lower() else ""}

    decision = handle_normalized_event(
        harness="claude",
        event=norm_event,
        session_id=session_id,
        cwd=cwd,
        transcript_path=str(transcript_path) if transcript_path else None,
        prompt_text=prompt_text,
        tool_name=tool_name,
        tool_input=tool_input,
        tool_output=tool_output,
    )

    if decision.action == "deny":
        sys.stderr.write(decision.reason + "\n")
        return 2

    if norm_event == "user_prompt" and decision.action == "warn_once" and decision.system_notice:
        json.dump(
            {
                "hookSpecificOutput": {
                    "hookEventName": "UserPromptSubmit",
                    "additionalContext": decision.system_notice,
                }
            },
            sys.stdout,
            ensure_ascii=False,
        )
        sys.stdout.write("\n")
        return 0

    return 0


def statusline_tap(payload: dict[str, Any]) -> str:
    session_id = str(payload.get("session_id") or "")
    ctx = payload.get("context_window") or {}
    pct = ctx.get("used_percentage") if isinstance(ctx, dict) else None
    if session_id and isinstance(pct, (int, float)):
        write_statusline_cache("claude", session_id, {"used_percentage": float(pct)})
    if not session_id:
        return ""
    sess = load_session("claude", session_id)
    if not sess:
        return ""
    state = sess.get("state", "ACTIVE")
    mins = int(float(sess.get("active_seconds") or 0.0) // 60)
    if state == "LOCKED":
        return f"LOCK({mins}m)"
    if state == "WARNED":
        return f"WARN({mins}m)"
    return f"{mins}m" if mins > 0 else ""
