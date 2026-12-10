"""Codex CLI hooks adapter."""

from __future__ import annotations

import json
import sys
from typing import Any

from ..core import handle_normalized_event

_EVENT_MAP = {
    "SessionStart": "session_start",
    "UserPromptSubmit": "user_prompt",
    "PreToolUse": "pre_tool",
    "PostToolUse": "post_tool",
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
    tool_output = payload.get("tool_output") if isinstance(payload.get("tool_output"), dict) else {}

    decision = handle_normalized_event(
        harness="codex",
        event=norm_event,
        session_id=session_id,
        cwd=cwd,
        transcript_path=str(transcript_path) if transcript_path else None,
        prompt_text=prompt_text,
        tool_name=tool_name,
        tool_input=tool_input,
        tool_output=tool_output,
    )

    if norm_event == "pre_tool" and decision.action == "deny":
        json.dump(
            {
                "hookSpecificOutput": {
                    "hookEventName": "PreToolUse",
                    "permissionDecision": "deny",
                    "permissionDecisionReason": decision.reason,
                }
            },
            sys.stdout,
            ensure_ascii=False,
        )
        sys.stdout.write("\n")
        return 0

    if norm_event == "user_prompt":
        if decision.action == "deny":
            sys.stderr.write(decision.reason + "\n")
            return 2
        if decision.action == "warn_once" and decision.system_notice:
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
