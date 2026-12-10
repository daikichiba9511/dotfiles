"""Antigravity (agy) hooks and statusline adapter."""

from __future__ import annotations

import json
import sys
from typing import Any

from ..core import handle_normalized_event
from ..store import load_session, write_statusline_cache

_EVENT_MAP = {
    "SessionStart": "session_start",
    "PreInvocation": "pre_invocation",
    "PostInvocation": "post_invocation",
    "PreToolUse": "pre_tool",
    "PostToolUse": "post_tool",
    "Stop": "stop",
}


def run_hook(event_name: str, payload: dict[str, Any]) -> int:
    norm_event = _EVENT_MAP.get(event_name, event_name.lower())
    session_id = str(payload.get("conversationId") or "unknown")
    cwd = str(payload.get("cwd") or "")
    if not cwd and isinstance(payload.get("workspacePaths"), list) and payload["workspacePaths"]:
        cwd = str(payload["workspacePaths"][0])
    transcript_path = payload.get("transcriptPath")
    last_user = payload.get("lastUserInput") if isinstance(payload.get("lastUserInput"), str) else None

    tool_call = payload.get("toolCall") if isinstance(payload.get("toolCall"), dict) else {}
    tool_name = str(tool_call.get("name") or "")
    tool_input = tool_call.get("args") if isinstance(tool_call.get("args"), dict) else {}
    tool_output: dict[str, Any] = {}
    if norm_event == "post_tool":
        err = payload.get("error") or ""
        tool_output = {"exit_code": 1 if err else 0, "error": str(err)}

    decision = handle_normalized_event(
        harness="agy",
        event=norm_event,
        session_id=session_id,
        cwd=cwd,
        transcript_path=str(transcript_path) if transcript_path else None,
        prompt_text=last_user if norm_event == "pre_invocation" else None,
        tool_name=tool_name,
        tool_input=tool_input,
        tool_output=tool_output,
    )

    out: dict[str, Any] = {}
    if norm_event == "pre_invocation":
        if decision.action == "deny":
            out = {
                "injectSteps": [{"errorMessage": {"userMessage": decision.reason}}],
                "terminationBehavior": "terminate",
            }
        elif decision.action == "warn_once" and decision.system_notice:
            out = {
                "injectSteps": [
                    {
                        "systemMessage": {
                            "systemMessage": decision.system_notice,
                            "metadata": {"source": "ctxguard"},
                        }
                    }
                ]
            }
    elif norm_event == "pre_tool":
        if decision.action == "deny":
            out = {"decision": "deny", "reason": decision.reason}
        else:
            out = {"decision": "allow"}
    elif norm_event == "stop":
        out = {"decision": "allow"}

    json.dump(out, sys.stdout, ensure_ascii=False)
    sys.stdout.write("\n")
    return 0


def statusline_tap(payload: dict[str, Any]) -> str:
    session_id = str(payload.get("conversation_id") or payload.get("conversationId") or payload.get("session_id") or "")
    ctx = payload.get("context_window") or {}
    pct = ctx.get("used_percentage") if isinstance(ctx, dict) else None
    if session_id and isinstance(pct, (int, float)):
        write_statusline_cache("agy", session_id, {"used_percentage": float(pct)})
    if not session_id:
        return ""
    sess = load_session("agy", session_id)
    if not sess:
        return ""
    state = sess.get("state", "ACTIVE")
    mins = int(float(sess.get("active_seconds") or 0.0) // 60)
    if state == "LOCKED":
        return f"LOCK({mins}m)"
    if state == "WARNED":
        return f"WARN({mins}m)"
    return f"{mins}m" if mins > 0 else ""
