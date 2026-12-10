"""CLI dispatcher for ctxguard (hooks, status, extend, handoff, check, resume, job)."""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
from typing import Any

from .adapters import agy, claude, codex
from .auditor import run_deliverable_audit
from .config import load_config
from .handoff import generate_handoff, render_resume_markdown, resolve_repo_info
from .store import list_sessions, load_latest_handoff, locked_json, session_path


def _read_stdin_json() -> dict[str, Any]:
    raw = sys.stdin.read()
    if not raw.strip():
        return {}
    try:
        data = json.loads(raw)
        return data if isinstance(data, dict) else {}
    except json.JSONDecodeError:
        return {}


def _cmd_hook(args: argparse.Namespace) -> int:
    payload = _read_stdin_json()
    try:
        if args.harness == "codex":
            return codex.run_hook(args.event, payload)
        if args.harness == "claude":
            return claude.run_hook(args.event, payload)
        if args.harness == "agy":
            return agy.run_hook(args.event, payload)
        return 0
    except Exception as exc:
        # Fail-open on internal hook error so normal work is never broken
        sys.stderr.write(f"[ctxguard hook error] {exc}\n")
        if args.harness == "agy":
            sys.stdout.write("{}\n")
        return 0


def _cmd_statusline_tap(args: argparse.Namespace) -> int:
    payload = _read_stdin_json()
    try:
        if args.harness == "claude":
            badge = claude.statusline_tap(payload)
        elif args.harness == "agy":
            badge = agy.statusline_tap(payload)
        else:
            badge = ""
        if badge:
            sys.stdout.write(badge)
    except Exception:
        pass
    return 0


def _pick_session(session_ref: str | None, cwd: str) -> tuple[str, str]:
    if session_ref and ":" in session_ref:
        h, sid = session_ref.split(":", 1)
        return (h, sid)
    sessions = list_sessions(cwd_filter=cwd)
    if not sessions:
        sessions = list_sessions()
    if not sessions:
        raise SystemExit("ctxguard: 該当するセッションが見つかりません。")
    if session_ref:
        for s in sessions:
            if s.get("session_id") == session_ref or str(s.get("session_id", "")).startswith(session_ref):
                return (str(s["harness"]), str(s["session_id"]))
        raise SystemExit(f"ctxguard: セッション '{session_ref}' が見つかりません。")
    latest = sessions[0]
    return (str(latest["harness"]), str(latest["session_id"]))


def _cmd_status(args: argparse.Namespace) -> int:
    cwd = os.getcwd() if not args.all else None
    sessions = list_sessions(cwd_filter=cwd)
    if not sessions:
        print("No ctxguard sessions recorded.")
        return 0
    for s in sessions[:15]:
        mins = float(s.get("active_seconds") or 0.0) / 60.0
        pct = f"{s['ctx_pct']}%" if s.get("ctx_pct") is not None else "-"
        toks = int(s.get("ctx_tokens") or 0)
        ext = " [extended]" if s.get("extended") else ""
        print(
            f"{s.get('harness')}:{s.get('session_id')}  state={s.get('state')}{ext}  "
            f"ctx={pct}/{toks}tok  active={mins:.1f}m  tools={s.get('tool_calls', 0)}  cwd={s.get('cwd', '')}"
        )
    return 0


def _cmd_extend(args: argparse.Namespace) -> int:
    harness, sid = _pick_session(args.session, os.getcwd())
    cfg = load_config()
    th = cfg["thresholds"]
    with locked_json(session_path(harness, sid)) as sess:
        if not sess:
            raise SystemExit("ctxguard: セッション状態が存在しません。")
        if sess.get("state") == "LOCKED":
            raise SystemExit("ctxguard: すでに LOCKED のセッションは延長できません。新セッションで `ctxguard resume` してください。")
        if sess.get("extended"):
            raise SystemExit("ctxguard: このセッションはすでに1回延長済みです（再延長不可）。")
        sess["extended"] = True

        lock_pct = float(th["lock_ctx_pct"])
        lock_toks = int(th["lock_ctx_tokens"])
        lock_min = float(th["lock_active_minutes"]) + float(th["extend_active_minutes"])
        lock_tools = int(th["lock_tool_calls"]) + int(th["extend_tool_calls"])

        cur_pct = sess.get("ctx_pct")
        cur_toks = int(sess.get("ctx_tokens") or 0)
        cur_min = float(sess.get("active_seconds") or 0.0) / 60.0
        cur_tools = int(sess.get("tool_calls") or 0)

        pct_str = (
            f"{max(0.0, lock_pct - float(cur_pct)):.1f}% left ({float(cur_pct):.1f}/{lock_pct:.0f}%)"
            if isinstance(cur_pct, (int, float))
            else f"- / {lock_pct:.0f}%"
        )
        tok_str = f"{max(0, lock_toks - cur_toks)} left ({cur_toks}/{lock_toks})"
        min_str = f"{max(0.0, lock_min - cur_min):.1f}m left ({cur_min:.1f}/{lock_min:.0f}m)"
        tool_str = f"{max(0, lock_tools - cur_tools)} left ({cur_tools}/{lock_tools})"

        print(
            f"Extended {harness}:{sid} once: +{th['extend_active_minutes']}m active time, "
            f"+{th['extend_tool_calls']} tool calls. (Context token cap and compaction lock remain enforced.)"
        )
        print(
            f"Remaining until lock: ctx_pct={pct_str} | ctx_tokens={tok_str} | "
            f"active={min_str} | tools={tool_str}"
        )
    return 0


def _cmd_allow_history(args: argparse.Namespace) -> int:
    harness, sid = _pick_session(args.session, os.getcwd())
    ttl_sec = int(args.ttl_minutes) * 60
    with locked_json(session_path(harness, sid)) as sess:
        if not sess:
            raise SystemExit("ctxguard: セッション状態が存在しません。")
        sess["allow_history_read_until"] = time.time() + ttl_sec
        print(f"Granted read-only history access for {harness}:{sid} for {args.ttl_minutes} minutes.")
    return 0


def _cmd_handoff(args: argparse.Namespace) -> int:
    harness, sid = _pick_session(args.session, os.getcwd())
    with locked_json(session_path(harness, sid)) as sess:
        if not sess:
            raise SystemExit("ctxguard: セッション状態が存在しません。")
        handoff, saved = generate_handoff(sess, stop_reason="manual_handoff")
        sess["handoff_path"] = str(saved)
        sess["handoff_id"] = handoff["handoff_id"]
        if args.lock:
            sess["state"] = "LOCKED"
            sess["lock_reason"] = "manual_handoff"
        print(f"Saved mechanical handoff: {saved} ({handoff['handoff_id']})")
    return 0


def _cmd_resume(args: argparse.Namespace) -> int:
    repo_root, branch = resolve_repo_info(os.getcwd())
    handoff = load_latest_handoff(repo_root, branch)
    if not handoff:
        raise SystemExit(f"ctxguard: {repo_root} ({branch}) の引き継ぎが見つかりません。")
    if args.raw_json:
        print(json.dumps(handoff, ensure_ascii=False, indent=2))
    else:
        print(render_resume_markdown(handoff))
    return 0


def _cmd_check(args: argparse.Namespace) -> int:
    verdict = run_deliverable_audit(
        cwd=os.getcwd(),
        source_harness=args.source_harness,
        auditor_harness=args.auditor_harness,
        auditor_model=args.model,
        explicit_files=args.files,
        requirement_override=args.requirement,
        test_cmd=args.test_cmd,
        dry_run=args.dry_run,
    )
    print(json.dumps(verdict, ensure_ascii=False, indent=2))
    if verdict.get("verdict") == "FAIL":
        return 1
    return 0


def _cmd_job(args: argparse.Namespace) -> int:
    harness, sid = _pick_session(args.session, os.getcwd())
    with locked_json(session_path(harness, sid)) as sess:
        if not sess:
            raise SystemExit("ctxguard: セッション状態が存在しません。")
        jobs = sess.setdefault("running_external_jobs", [])
        entry = {"job_id": args.job_id, "artifact_path": args.artifact_path, "status": args.status}
        for idx, existing in enumerate(jobs):
            if isinstance(existing, dict) and existing.get("job_id") == args.job_id:
                jobs[idx] = {**existing, **entry}
                print(f"Updated external job {args.job_id} ({args.status}) on {harness}:{sid}.")
                return 0
        jobs.append(entry)
        print(f"Registered external job {args.job_id} ({args.status}) on {harness}:{sid}.")
    return 0


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="ctxguard", description="Cross-harness session TTL, clean handoff, and deliverable-only audit.")
    sub = p.add_subparsers(dest="cmd", required=True)

    p_hook = sub.add_parser("hook", help="Internal hook entrypoint called by Codex/Claude/Antigravity")
    p_hook.add_argument("harness", choices=["codex", "claude", "agy"])
    p_hook.add_argument("event")
    p_hook.set_defaults(func=_cmd_hook)

    p_tap = sub.add_parser("statusline-tap", help="Cache statusline usage and emit compact badge")
    p_tap.add_argument("harness", choices=["claude", "agy"])
    p_tap.set_defaults(func=_cmd_statusline_tap)

    p_st = sub.add_parser("status", help="Show tracked session states")
    p_st.add_argument("--all", action="store_true", help="Show sessions across all directories")
    p_st.set_defaults(func=_cmd_status)

    p_ext = sub.add_parser("extend", help="Human-only one-time active-time extension")
    p_ext.add_argument("--session", help="Session reference (<harness>:<id> or prefix)")
    p_ext.set_defaults(func=_cmd_extend)

    p_hist = sub.add_parser("allow-history", help="Human-only temporary read-only history grant")
    p_hist.add_argument("--session", help="Session reference (<harness>:<id> or prefix)")
    p_hist.add_argument("--ttl-minutes", type=int, default=20)
    p_hist.set_defaults(func=_cmd_allow_history)

    p_hf = sub.add_parser("handoff", help="Generate mechanical handoff snapshot now")
    p_hf.add_argument("--session", help="Session reference (<harness>:<id> or prefix)")
    p_hf.add_argument("--lock", action="store_true", help="Also transition session to LOCKED")
    p_hf.set_defaults(func=_cmd_handoff)

    p_res = sub.add_parser("resume", help="Print latest clean mechanical handoff for a fresh session")
    p_res.add_argument("--raw-json", action="store_true")
    p_res.set_defaults(func=_cmd_resume)

    p_chk = sub.add_parser("check", help="Run deliverable-only anti-sycophancy third-party audit")
    p_chk.add_argument("--source-harness", choices=["codex", "claude", "agy"])
    p_chk.add_argument("--auditor-harness", choices=["codex", "claude", "agy"])
    p_chk.add_argument("--model", help="Override auditor model name")
    p_chk.add_argument("--files", nargs="*", help="Explicit deliverable files to audit")
    p_chk.add_argument("--requirement", help="Override raw user requirement text")
    p_chk.add_argument("--test-cmd", help="Clean test command to run outside LLM before audit")
    p_chk.add_argument("--dry-run", action="store_true", help="Build cleanroom packet only without calling auditor LLM")
    p_chk.set_defaults(func=_cmd_check)

    p_job = sub.add_parser("job", help="Register long-running external job for handoff tracking")
    p_job.add_argument("job_id")
    p_job.add_argument("artifact_path")
    p_job.add_argument("--status", default="running")
    p_job.add_argument("--session")
    p_job.set_defaults(func=_cmd_job)

    return p


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    return int(args.func(args))
