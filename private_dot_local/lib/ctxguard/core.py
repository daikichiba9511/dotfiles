"""Core session TTL state machine, incremental transcript parsers, and policy enforcement."""

from __future__ import annotations

import glob
import json
import os
import re
import time
from dataclasses import dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from .config import get_state_dir, load_config
from .handoff import (
    compute_workspace_tree_digest,
    generate_handoff,
    is_check_command,
    resolve_repo_info,
    sanitize_command,
)
from .store import (
    append_metric,
    load_statusline_cache,
    locked_json,
    session_path,
)

_EXTEND_BYPASS_RE = re.compile(r"\bctxguard\s+(?:extend|allow-history)\b")
_SHELL_WRITE_RE = re.compile(r"(?:>>?|\b(?:rm|mv|cp|tee|sed\s+-i|perl\s+-i|chmod|chown|git\s+(?:commit|push|reset|checkout|apply))\b)")


@dataclass(frozen=True)
class HookDecision:
    action: str  # "allow" | "warn_once" | "deny"
    reason: str = ""
    system_notice: str = ""
    state: str = "ACTIVE"


def _parse_iso_ts(raw: Any) -> float | None:
    if not isinstance(raw, str) or not raw:
        return None
    try:
        s = raw.replace("Z", "+00:00")
        return datetime.fromisoformat(s).timestamp()
    except ValueError:
        return None


def _is_auditor_process() -> bool:
    return os.environ.get("CTXGUARD_ROLE") == "auditor" or int(os.environ.get("CTXGUARD_DEPTH", "0") or 0) > 0


def _find_codex_transcript(session_id: str) -> str | None:
    if not session_id or session_id == "unknown":
        return None
    pattern = str(Path.home() / ".codex" / "sessions" / "*" / "*" / "*" / f"*{session_id}*.jsonl")
    matches = sorted(glob.glob(pattern))
    return matches[-1] if matches else None


def _update_transcript_usage(harness: str, session: dict[str, Any], transcript_path: str | None) -> None:
    """Incrementally read new lines from harness transcript JSONL (O(delta bytes))."""
    if not transcript_path and harness == "codex":
        transcript_path = session.get("transcript_path") or _find_codex_transcript(str(session.get("session_id", "")))
    if not transcript_path or not os.path.isfile(transcript_path):
        return

    session["transcript_path"] = transcript_path
    offset = int(session.get("transcript_offset", 0))
    try:
        size = os.path.getsize(transcript_path)
        if size < offset:
            offset = 0
        if size == offset:
            return
        with open(transcript_path, "rb") as f:
            f.seek(offset)
            chunk = f.read()
            new_offset = f.tell()
    except OSError:
        return

    session["transcript_offset"] = new_offset
    lines = chunk.decode("utf-8", errors="replace").splitlines()
    prev_ctx = int(session.get("ctx_tokens", 0))

    for line in lines:
        line = line.strip()
        if not line:
            continue
        try:
            obj = json.loads(line)
        except json.JSONDecodeError:
            continue
        if not isinstance(obj, dict):
            continue

        # Capture start timestamp if missing
        if not session.get("started_at"):
            ts = _parse_iso_ts(obj.get("timestamp") or obj.get("created_at"))
            if ts:
                session["started_at"] = ts

        if harness == "codex":
            payload = obj.get("payload")
            if obj.get("type") == "event_msg" and isinstance(payload, dict):
                ptype = payload.get("type")
                if ptype in ("context_compacted", "compacted"):
                    session["compaction_detected"] = True
                elif ptype == "token_count":
                    info = payload.get("info")
                    if isinstance(info, dict):
                        last_u = info.get("last_token_usage") or {}
                        ctx_win = info.get("model_context_window")
                        if isinstance(last_u, dict):
                            inp = int(last_u.get("input_tokens") or 0)
                            out = int(last_u.get("output_tokens") or 0)
                            tot = int(last_u.get("total_tokens") or (inp + out))
                            # Prefer input occupancy (cached_input_tokens is already included in Codex input_tokens)
                            curr = inp if inp > 0 else tot
                            if curr > 0:
                                session["ctx_tokens"] = curr
                                session["max_seen_ctx_tokens"] = max(int(session.get("max_seen_ctx_tokens", 0)), curr)
                        if isinstance(ctx_win, (int, float)) and ctx_win > 0:
                            session["model_context_window"] = int(ctx_win)
                            if session.get("ctx_tokens", 0) > 0:
                                session["ctx_pct"] = round((session["ctx_tokens"] / float(ctx_win)) * 100.0, 1)

        elif harness == "claude":
            if obj.get("isSidechain") is True:
                session["is_subagent"] = True
            if obj.get("type") == "system" and obj.get("subtype") == "compact_boundary":
                session["compaction_detected"] = True
            msg = obj.get("message")
            if isinstance(msg, dict) and isinstance(msg.get("usage"), dict):
                u = msg["usage"]
                curr = (
                    int(u.get("input_tokens") or 0)
                    + int(u.get("cache_creation_input_tokens") or 0)
                    + int(u.get("cache_read_input_tokens") or 0)
                )
                if curr > 0:
                    session["ctx_tokens"] = curr
                    session["max_seen_ctx_tokens"] = max(int(session.get("max_seen_ctx_tokens", 0)), curr)

        elif harness == "agy":
            inp = int(obj.get("input_tokens") or 0)
            cache_r = int(obj.get("cache_read_tokens") or 0)
            curr = max(inp, inp + cache_r) if cache_r > 0 and inp < cache_r else (inp if inp > 0 else cache_r)
            if curr > 0:
                session["ctx_tokens"] = curr
                session["max_seen_ctx_tokens"] = max(int(session.get("max_seen_ctx_tokens", 0)), curr)

    # Fallback compaction detection on sharp confirmed context drop (>=40% drop from >=80k)
    curr_ctx = int(session.get("ctx_tokens", 0))
    max_seen = int(session.get("max_seen_ctx_tokens", 0))
    if max_seen >= 80000 and prev_ctx >= 80000 and 0 < curr_ctx < int(max_seen * 0.60):
        session["compaction_detected"] = True


def _refresh_statusline_usage(harness: str, session_id: str, session: dict[str, Any]) -> None:
    cached = load_statusline_cache(harness, session_id)
    if not cached:
        return
    pct = cached.get("used_percentage")
    if isinstance(pct, (int, float)) and pct >= 0:
        session["ctx_pct"] = round(float(pct), 1)


def _check_history_block(
    harness: str,
    session_id: str,
    session: dict[str, Any],
    tool_name: str,
    tool_input: dict[str, Any],
    cfg: dict[str, Any],
    now: float,
) -> str | None:
    """Return denial reason if tool tries to read past transcripts or bypass ctxguard."""
    hb = cfg.get("history_block", {})
    if not hb.get("enabled", True):
        return None

    # Always block agent from self-extending or self-granting history access
    cmd_str = str(tool_input.get("command") or tool_input.get("CommandLine") or "")
    if cmd_str and _EXTEND_BYPASS_RE.search(cmd_str):
        return "ctxguard: `ctxguard extend` / `allow-history` は人間が別ターミナルから直接実行してください。"

    # Collect candidate target strings from tool arguments
    targets: list[str] = []
    for key in ("file_path", "path", "Path", "TargetFile", "SearchPath", "DirectoryPath", "command", "CommandLine"):
        val = tool_input.get(key)
        if isinstance(val, str) and val:
            targets.append(val)
    if not targets:
        return None

    home = str(Path.home())
    state_dir = str(get_state_dir())
    blocked_prefixes = [
        f"{home}/.codex/sessions",
        f"{home}/.codex/history.jsonl",
        f"{home}/.codex/memories",
        f"{home}/.claude/projects",
        f"{home}/.claude/history.jsonl",
        state_dir,
    ]
    agy_brain = f"{home}/.gemini/antigravity-cli/brain"
    agy_app_brain = f"{home}/.gemini/antigravity/brain"

    allow_until = float(session.get("allow_history_read_until") or 0.0)
    history_allowed = now < allow_until

    for raw in targets:
        expanded = raw.replace("~", home).replace("$HOME", home)
        # Check ctxguard own state directory (never allow agent access even during /reflect)
        if state_dir in expanded:
            return "ctxguard: 状態ディレクトリへの直接アクセスは禁止されています。"

        # Check standard history locations
        for pref in blocked_prefixes[:-1]:
            if pref in expanded:
                if history_allowed and not _SHELL_WRITE_RE.search(cmd_str):
                    return None
                return (
                    f"ctxguard: 過去セッション履歴 ({pref}) の検索・読取はノイズ混入防止のため遮断されています。"
                    " /reflect または /automate-me を人間が明示起動した場合のみ許可されます。"
                )

        # Antigravity brain: allow current conversation's non-log files, block transcripts & other conversations
        for brain_root in (agy_brain, agy_app_brain):
            if brain_root in expanded:
                is_transcript = "transcript" in expanded and ".system_generated/logs" in expanded
                is_current = bool(session_id and session_id != "unknown" and f"{brain_root}/{session_id}" in expanded)
                if is_current and not is_transcript:
                    continue
                if history_allowed and not _SHELL_WRITE_RE.search(cmd_str):
                    return None
                return (
                    "ctxguard: 過去の Antigravity トランスクリプト・他セッション領域へのアクセスは遮断されています。"
                    " /reflect または /automate-me を人間が明示起動した場合のみ許可されます。"
                )

    return None


def _record_post_tool_telemetry(session: dict[str, Any], tool_name: str, tool_input: dict[str, Any], tool_output: dict[str, Any]) -> None:
    """Passively collect objective file touches and sanitized command receipts."""
    cwd = session.get("cwd") or os.getcwd()
    repo_root, _ = resolve_repo_info(cwd)

    # Record file reads/edits
    t_lower = tool_name.lower()
    file_path = tool_input.get("file_path") or tool_input.get("path") or tool_input.get("Path")
    if isinstance(file_path, str) and file_path:
        try:
            abs_p = os.path.realpath(file_path if os.path.isabs(file_path) else os.path.join(cwd, file_path))
            rel_p = os.path.relpath(abs_p, repo_root) if abs_p.startswith(repo_root + os.sep) else None
        except OSError:
            rel_p = None
        if rel_p and not rel_p.startswith(".."):
            touched = session.setdefault("touched_files", {})
            entry = touched.setdefault(rel_p, {"reads": 0, "line_ranges": [], "edited": False})
            if any(k in t_lower for k in ("edit", "write", "patch", "replace")):
                entry["edited"] = True
            else:
                entry["reads"] = int(entry.get("reads", 0)) + 1
                s_line = tool_input.get("StartLine") or tool_input.get("offset")
                e_line = tool_input.get("EndLine") or tool_input.get("limit")
                if s_line is not None:
                    rng = f"{s_line}-{e_line}" if e_line is not None else str(s_line)
                    if rng not in entry["line_ranges"] and len(entry["line_ranges"]) < 6:
                        entry["line_ranges"].append(rng)

    # Record sanitized shell commands
    if t_lower in ("bash", "run_command", "shell", "exec_command"):
        raw_cmd = str(tool_input.get("command") or tool_input.get("CommandLine") or "")
        cleaned = sanitize_command(raw_cmd)
        if not cleaned:
            return
        exit_code = tool_output.get("exit_code")
        err_text = str(tool_output.get("stderr") or tool_output.get("error") or "")
        if exit_code is None:
            exit_code = 1 if err_text else 0
        tail = [ln[:200] for ln in err_text.splitlines()[-10:] if ln.strip()]

        if is_check_command(cleaned):
            tree_sha, _ = compute_workspace_tree_digest(repo_root)
            receipts = session.setdefault("check_receipts", [])
            receipts.append(
                {
                    "cmd": cleaned,
                    "exit_code": int(exit_code),
                    "timestamp": datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds"),
                    "input_tree_sha256": tree_sha,
                    "stderr_tail": tail,
                }
            )
            del receipts[:-20]
        elif int(exit_code) != 0:
            failed = session.setdefault("failed_commands", [])
            failed.append(
                {
                    "cmd": cleaned,
                    "exit_code": int(exit_code),
                    "timestamp": datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds"),
                    "stderr_tail": tail,
                }
            )
            del failed[:-15]


def _check_thresholds(session: dict[str, Any], cfg: dict[str, Any]) -> tuple[str | None, str | None]:
    """Return (warn_reason, lock_reason) based on configured thresholds."""
    th = cfg["thresholds"]
    extended = bool(session.get("extended", False))

    ctx_pct = session.get("ctx_pct")
    ctx_tokens = int(session.get("ctx_tokens") or 0)
    active_min = float(session.get("active_seconds") or 0.0) / 60.0
    tool_calls = int(session.get("tool_calls") or 0)

    lock_active_min = float(th["lock_active_minutes"]) + (float(th["extend_active_minutes"]) if extended else 0.0)
    lock_tools = int(th["lock_tool_calls"]) + (int(th["extend_tool_calls"]) if extended else 0)

    # LOCK checks (token ceiling and compaction are NEVER extended)
    if th.get("lock_on_compaction", True) and session.get("compaction_detected"):
        return (None, "compaction_detected")
    if isinstance(ctx_pct, (int, float)) and ctx_pct >= float(th["lock_ctx_pct"]):
        return (None, f"ctx_pct={ctx_pct:.1f}%>={th['lock_ctx_pct']}%")
    if ctx_tokens >= int(th["lock_ctx_tokens"]):
        return (None, f"ctx_tokens={ctx_tokens}>={th['lock_ctx_tokens']}")
    if active_min >= lock_active_min:
        return (None, f"active_min={active_min:.1f}>={lock_active_min:.0f}m")
    if tool_calls >= lock_tools:
        return (None, f"tool_calls={tool_calls}>={lock_tools}")

    # WARN checks
    if isinstance(ctx_pct, (int, float)) and ctx_pct >= float(th["warn_ctx_pct"]):
        return (f"ctx_pct={ctx_pct:.1f}%>={th['warn_ctx_pct']}%", None)
    if ctx_tokens >= int(th["warn_ctx_tokens"]):
        return (f"ctx_tokens={ctx_tokens}>={th['warn_ctx_tokens']}", None)
    if active_min >= float(th["warn_active_minutes"]):
        return (f"active_min={active_min:.1f}>={th['warn_active_minutes']}m", None)
    if tool_calls >= int(th["warn_tool_calls"]):
        return (f"tool_calls={tool_calls}>={th['warn_tool_calls']}", None)

    return (None, None)


def handle_normalized_event(
    *,
    harness: str,
    event: str,
    session_id: str,
    cwd: str = "",
    transcript_path: str | None = None,
    prompt_text: str | None = None,
    tool_name: str = "",
    tool_input: dict[str, Any] | None = None,
    tool_output: dict[str, Any] | None = None,
) -> HookDecision:
    """Process a normalized lifecycle event across Codex / Claude Code / Antigravity."""
    # Auditor recursion & write-lock guard
    if _is_auditor_process():
        if event == "pre_tool":
            t_low = tool_name.lower()
            if any(k in t_low for k in ("bash", "command", "write", "edit", "patch", "delete", "mcp", "subagent")):
                return HookDecision(action="deny", reason="ctxguard auditor: write/shell tools are disabled.", state="AUDITOR")
        return HookDecision(action="allow", state="AUDITOR")

    cfg = load_config()
    now = time.time()
    spath = session_path(harness, session_id)

    with locked_json(spath) as session:
        # Initialize session record on first sight
        if not session:
            repo_root, branch = resolve_repo_info(cwd or os.getcwd())
            session.update(
                {
                    "harness": harness,
                    "session_id": session_id,
                    "state": "ACTIVE",
                    "cwd": cwd or os.getcwd(),
                    "repo_root": repo_root,
                    "branch": branch,
                    "started_at": now,
                    "last_event_at": now,
                    "active_seconds": 0.0,
                    "tool_calls": 0,
                    "ctx_tokens": 0,
                    "max_seen_ctx_tokens": 0,
                    "ctx_pct": None,
                    "compaction_detected": False,
                    "extended": False,
                    "delivered_notices": [],
                    "user_inputs": [],
                    "touched_files": {},
                    "check_receipts": [],
                    "failed_commands": [],
                    "running_external_jobs": [],
                    "allow_history_read_until": 0.0,
                    "handoff_path": None,
                }
            )
            # Capture initial base commit
            from .handoff import _run_git
            session["base_commit"] = _run_git(repo_root, ["rev-parse", "HEAD"]) or ""
        else:
            if cwd:
                session["cwd"] = cwd

        # Update active time with 5-min gap cap (never counts overnight idle)
        gap_cap = float(cfg["thresholds"]["active_gap_cap_seconds"])
        last_ts = float(session.get("last_event_at") or now)
        delta = max(0.0, now - last_ts)
        session["active_seconds"] = round(float(session.get("active_seconds") or 0.0) + min(delta, gap_cap), 2)
        session["last_event_at"] = now

        # Update token usage from transcript & statusline cache
        _update_transcript_usage(harness, session, transcript_path)
        _refresh_statusline_usage(harness, session_id, session)

        # Handle explicit user prompt capture & /reflect|/automate-me exemption
        if event in ("user_prompt", "pre_invocation") and prompt_text:
            clean_prompt = prompt_text.strip()
            if clean_prompt:
                inputs = session.setdefault("user_inputs", [])
                if not inputs or inputs[-1].get("raw_text") != clean_prompt:
                    inputs.append(
                        {
                            "timestamp": datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds"),
                            "raw_text": clean_prompt[:4000],
                        }
                    )
                    del inputs[20:]  # preserve root requirements + recent corrections

                # Grant temporary read-only history access ONLY on explicit human skill invocation
                skills = cfg.get("history_block", {}).get("explicit_skills", ["reflect", "automate-me"])
                skill_pat = re.compile(r"(?:^|\s)(?:/|\$)(?:" + "|".join(re.escape(s) for s in skills) + r")\b")
                if skill_pat.search(clean_prompt):
                    ttl = float(cfg.get("history_block", {}).get("explicit_skill_ttl_seconds", 1200))
                    session["allow_history_read_until"] = now + ttl

        # Handle PreCompact immediately
        if event == "pre_compact":
            session["compaction_detected"] = True

        # Handle PostToolUse passive telemetry
        if event == "post_tool":
            session["tool_calls"] = int(session.get("tool_calls") or 0) + 1
            _record_post_tool_telemetry(session, tool_name, tool_input or {}, tool_output or {})

        # If already LOCKED -> Fail-closed unconditionally
        if session.get("state") == "LOCKED":
            hpath = session.get("handoff_path") or ""
            msg = (
                f"ctxguard: セッション期限に到達したためロック済みです ({session.get('lock_reason')})。"
                f" 機械生成ハンドオフ: {hpath}。"
                " 新しいセッションを起動し `ctxguard resume`（および任意で `ctxguard check`）で再開してください。"
            )
            if event in ("pre_tool", "user_prompt", "pre_invocation", "pre_compact"):
                return HookDecision(action="deny", reason=msg, state="LOCKED")
            return HookDecision(action="allow", state="LOCKED")

        # Evaluate thresholds
        warn_reason, lock_reason = _check_thresholds(session, cfg)

        if lock_reason:
            session["state"] = "LOCKED"
            session["lock_reason"] = lock_reason
            handoff, saved_path = generate_handoff(session, stop_reason=lock_reason)
            session["handoff_path"] = str(saved_path)
            session["handoff_id"] = handoff["handoff_id"]
            append_metric(
                {
                    "timestamp": datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds"),
                    "harness": harness,
                    "session_id": session_id,
                    "stop_reason": lock_reason,
                    "peak_ctx_tokens": session.get("max_seen_ctx_tokens", 0),
                    "ctx_pct": session.get("ctx_pct"),
                    "active_min": round(float(session.get("active_seconds", 0.0)) / 60.0, 1),
                    "tool_calls": session.get("tool_calls", 0),
                    "extended": bool(session.get("extended", False)),
                    "handoff_id": handoff["handoff_id"],
                }
            )
            msg = (
                f"ctxguard: 寿命上限 ({lock_reason}) に到達したためセッションをロックし、"
                f"機械生成ハンドオフを保存しました ({saved_path})。"
                " 旧セッションでの継続・Compaction は禁止です。新セッションで `ctxguard resume`（監査は `ctxguard check`）を使ってください。"
            )
            if event in ("pre_tool", "user_prompt", "pre_invocation", "pre_compact"):
                return HookDecision(action="deny", reason=msg, state="LOCKED")
            return HookDecision(action="allow", state="LOCKED")

        # Check past-transcript & self-bypass policy on PreToolUse
        if event == "pre_tool":
            denial = _check_history_block(harness, session_id, session, tool_name, tool_input or {}, cfg, now)
            if denial:
                return HookDecision(action="deny", reason=denial, state=session["state"])

        # Handle WARN (inject ONCE per session!)
        if warn_reason:
            session["state"] = "WARNED"
            delivered = session.setdefault("delivered_notices", [])
            if "WARN" not in delivered and event in ("user_prompt", "pre_invocation"):
                delivered.append("WARN")
                notice = (
                    f"[ctxguard WARN] セッション上限に近づいています ({warn_reason})。"
                    " 新しい大規模変更に着手せず、現在の作業を検証・区切りよく着地させてください。"
                    " 上限到達時は自動ロック＋機械ハンドオフ生成となります。"
                )
                return HookDecision(action="warn_once", system_notice=notice, state="WARNED")

        return HookDecision(action="allow", state=session["state"])
