"""100% machine-generated, zero-model-prose handoff builder and renderer."""

from __future__ import annotations

import hashlib
import json
import os
import re
import shutil
import subprocess
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from .config import load_config
from .store import load_latest_handoff, save_handoff

# Commands that are purely text-emitting or trivial shell printing (blocked from command_ledger)
_TRIVIAL_PRINT_RE = re.compile(r"^\s*(?:echo|printf|cat\s*<<|true|:)\b", re.IGNORECASE)
_CHECK_CMD_RE = re.compile(
    r"\b(pytest|unittest|cargo\s+(?:test|check|clippy)|npm\s+(?:test|run\s+(?:test|lint|build|typecheck))|"
    r"pnpm\s+(?:test|lint|build)|bun\s+test|go\s+test|ruff|mypy|pyright|tsc|eslint|biome|chezmoi\s+apply\s+--dry-run)\b",
    re.IGNORECASE,
)

EXCLUDED_DELIVERABLE_DIRS = {
    ".git",
    ".claude",
    ".codex",
    ".gemini",
    ".cursor",
    ".ctxguard",
    ".herdr",
    "__pycache__",
    "node_modules",
    ".venv",
    "venv",
}
EXCLUDED_MEMO_PATTERNS = (
    re.compile(r"(^|/)[^/]*PLAN[^/]*\.md$", re.IGNORECASE),
    re.compile(r"(^|/)[^/]*HANDOFF[^/]*\.md$", re.IGNORECASE),
    re.compile(r"(^|/)[^/]*NOTES[^/]*\.md$", re.IGNORECASE),
    re.compile(r"(^|/)[^/]*SCRATCH[^/]*$", re.IGNORECASE),
    re.compile(r"(^|/)[^/]*TODO[^/]*\.md$", re.IGNORECASE),
    re.compile(r"\.log$", re.IGNORECASE),
)


def strip_shell_comments(cmd: str) -> str:
    """Strip unquoted `# ...` shell comments to prevent prose smuggling via commands."""
    out: list[str] = []
    in_single = False
    in_double = False
    escaped = False
    for ch in cmd:
        if escaped:
            out.append(ch)
            escaped = False
            continue
        if ch == "\\" and not in_single:
            out.append(ch)
            escaped = True
            continue
        if ch == "'" and not in_double:
            in_single = not in_single
            out.append(ch)
            continue
        if ch == '"' and not in_single:
            in_double = not in_double
            out.append(ch)
            continue
        if ch == "#" and not in_single and not in_double:
            break
        out.append(ch)
    return "".join(out).strip()


def sanitize_command(cmd: str) -> str | None:
    cleaned = strip_shell_comments(cmd)
    if not cleaned or _TRIVIAL_PRINT_RE.match(cleaned):
        return None
    return cleaned[:400]


def is_check_command(cmd: str) -> bool:
    return bool(_CHECK_CMD_RE.search(cmd))


def _run_git(cwd: str, args: list[str], timeout: float = 5.0) -> str | None:
    try:
        res = subprocess.run(
            ["git", "-C", cwd, "--no-optional-locks", *args],
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
        if res.returncode != 0:
            return None
        return res.stdout.strip()
    except (OSError, subprocess.SubprocessError):
        return None


def resolve_repo_info(cwd: str) -> tuple[str, str]:
    if not cwd or not os.path.isdir(cwd):
        return (cwd or os.getcwd(), "no-git")
    root = _run_git(cwd, ["rev-parse", "--show-toplevel"])
    if not root:
        return (os.path.realpath(cwd), "no-git")
    branch = _run_git(root, ["branch", "--show-current"]) or "detached"
    return (os.path.realpath(root), branch)


def is_excluded_non_deliverable(rel_path: str, requirements_text: str = "") -> bool:
    norm = rel_path.replace("\\", "/").lstrip("./")
    parts = norm.split("/")
    if any(p in EXCLUDED_DELIVERABLE_DIRS for p in parts):
        return True
    for pat in EXCLUDED_MEMO_PATTERNS:
        if pat.search(norm):
            # Keep memo-named file ONLY if explicitly named as a standalone path/filename in user's raw requirement
            basename = parts[-1]
            if requirements_text:
                for token in (norm, basename):
                    tok_re = re.compile(
                        r"(?<![A-Za-z0-9_.-])" + re.escape(token) + r"(?![A-Za-z0-9_.-])"
                    )
                    if tok_re.search(requirements_text):
                        return False
            return True
    return False


def compute_workspace_tree_digest(repo_root: str, requirements_text: str = "") -> tuple[str, dict[str, str]]:
    """Compute SHA-256 digest over current modified/untracked deliverable files."""
    if not os.path.isdir(repo_root):
        return ("empty", {})
    status_out = _run_git(repo_root, ["status", "--porcelain", "-uall"])
    changed_files: dict[str, str] = {}
    h = hashlib.sha256()
    head = _run_git(repo_root, ["rev-parse", "HEAD"]) or "no-head"
    h.update(f"HEAD:{head}\n".encode("utf-8"))

    if status_out:
        for line in status_out.splitlines():
            if len(line) < 4:
                continue
            rel = line[3:].strip()
            if " -> " in rel:
                rel = rel.split(" -> ", 1)[1].strip()
            if is_excluded_non_deliverable(rel, requirements_text):
                continue
            full = Path(repo_root) / rel
            if full.is_file() and not full.is_symlink():
                try:
                    data = full.read_bytes()
                    file_sha = hashlib.sha256(data).hexdigest()
                except OSError:
                    file_sha = "unreadable"
            else:
                file_sha = "deleted_or_nonfile"
            changed_files[rel] = file_sha
            h.update(f"{rel}:{file_sha}\n".encode("utf-8"))

    return (h.hexdigest(), changed_files)


def collect_repo_state(repo_root: str, base_commit: str | None, requirements_text: str = "") -> dict[str, Any]:
    head = _run_git(repo_root, ["rev-parse", "HEAD"]) or ""
    branch = _run_git(repo_root, ["branch", "--show-current"]) or "detached"
    status_raw = _run_git(repo_root, ["status", "--porcelain"]) or ""
    status_lines = [
        ln for ln in status_raw.splitlines()
        if len(ln) >= 4 and not is_excluded_non_deliverable(ln[3:].strip(), requirements_text)
    ]
    diff_stat = _run_git(repo_root, ["diff", "--stat"]) or ""
    tree_sha, changed_sha = compute_workspace_tree_digest(repo_root, requirements_text)
    return {
        "repo_root": repo_root,
        "branch": branch,
        "base_commit": base_commit or head,
        "head_commit": head,
        "status_porcelain": status_lines[:80],
        "diff_stat": diff_stat[:2000],
        "workspace_tree_sha256": tree_sha,
        "changed_files_sha256": changed_sha,
    }


_PUEUE_STATUS_PRIORITY = {"running": 0, "paused": 1, "queued": 2, "stashed": 3}


def _find_pueue_bin() -> str | None:
    override = os.environ.get("CTXGUARD_PUEUE_BIN")
    if override is not None:
        return override if (override and os.path.isfile(override) and os.access(override, os.X_OK)) else None
    found = shutil.which("pueue")
    if found:
        return found
    for cand in (Path.home() / ".cargo" / "bin" / "pueue", Path.home() / ".local" / "bin" / "pueue"):
        if cand.is_file() and os.access(cand, os.X_OK):
            return str(cand)
    return None


def _normalize_pueue_status(raw_status: Any) -> tuple[str | None, str | None]:
    """Normalize pueue v3/v4 task status into (status_name, enqueue_at)."""
    if isinstance(raw_status, str):
        low = raw_status.strip().lower()
        if low in _PUEUE_STATUS_PRIORITY:
            return (low, None)
        return (None, None)
    if isinstance(raw_status, dict) and raw_status:
        key, val = next(iter(raw_status.items()))
        low = str(key).strip().lower()
        if low in _PUEUE_STATUS_PRIORITY:
            enqueue_at = val.get("enqueue_at") if isinstance(val, dict) else None
            return (low, str(enqueue_at) if enqueue_at else None)
    return (None, None)


def _normalize_pueue_group_status(raw_group: Any) -> str | None:
    if not isinstance(raw_group, dict):
        return None
    st = raw_group.get("status")
    if isinstance(st, str):
        return st
    if isinstance(st, dict) and st:
        return str(next(iter(st.keys())))
    return None


def _pueue_task_log_artifact(task_id: str) -> str:
    xdg_data = os.environ.get("XDG_DATA_HOME")
    base = Path(xdg_data).expanduser() if xdg_data else Path.home() / ".local" / "share"
    log_path = base / "pueue" / "task_logs" / f"{task_id}.log"
    if log_path.is_file():
        return str(log_path)
    return f"pueue log {task_id}"


def collect_pueue_jobs(repo_root: str, cfg: dict[str, Any] | None = None) -> list[dict[str, Any]]:
    """Snapshot active/queued pueue tasks belonging to repo_root (fail-open)."""
    ext_cfg = (cfg or load_config()).get("external_jobs", {})
    if not ext_cfg.get("pueue_enabled", True):
        return []

    pueue_bin = _find_pueue_bin()
    if not pueue_bin:
        return []

    timeout = float(ext_cfg.get("pueue_timeout_seconds", 3))
    max_tasks = max(1, int(ext_cfg.get("pueue_max_tasks", 20)))
    include_scheduled_stashed = bool(ext_cfg.get("pueue_include_scheduled_stashed", True))

    try:
        res = subprocess.run(
            [pueue_bin, "status", "--json", "status!=success status!=failed"],
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
        if res.returncode != 0 or not res.stdout.strip():
            return []
        payload = json.loads(res.stdout)
    except (OSError, subprocess.SubprocessError, json.JSONDecodeError):
        return []

    if not isinstance(payload, dict):
        return []
    tasks = payload.get("tasks")
    groups = payload.get("groups") if isinstance(payload.get("groups"), dict) else {}
    if not isinstance(tasks, dict):
        return []

    norm_repo = os.path.realpath(repo_root)
    repo_prefix = norm_repo.rstrip(os.sep) + os.sep
    discovered: list[tuple[int, int, dict[str, Any]]] = []

    for tid_key, task in tasks.items():
        if not isinstance(task, dict):
            continue
        status_name, enqueue_at = _normalize_pueue_status(task.get("status"))
        if not status_name:
            continue
        if status_name == "stashed" and (not include_scheduled_stashed or not enqueue_at):
            continue

        task_path_raw = task.get("path")
        if not isinstance(task_path_raw, str) or not task_path_raw:
            continue
        try:
            norm_task = os.path.realpath(task_path_raw)
        except OSError:
            continue
        if norm_task != norm_repo and not norm_task.startswith(repo_prefix):
            continue

        raw_id = task.get("id", tid_key)
        tid_str = str(raw_id)
        try:
            tid_num = int(raw_id)
        except (TypeError, ValueError):
            tid_num = -1

        raw_cmd = str(task.get("command") or task.get("original_command") or "")
        cleaned_cmd = sanitize_command(raw_cmd) or strip_shell_comments(raw_cmd)[:400]
        raw_label = task.get("label")
        label = " ".join(str(raw_label).split())[:120] if raw_label else None
        group = str(task.get("group") or "default")
        group_status = _normalize_pueue_group_status(groups.get(group))
        deps = task.get("dependencies")
        deps_list = [int(d) for d in deps if isinstance(d, int)] if isinstance(deps, list) else []

        entry: dict[str, Any] = {
            "job_id": f"pueue:{tid_str}",
            "source": "pueue",
            "status": status_name,
            "artifact_path": _pueue_task_log_artifact(tid_str),
            "group": group,
        }
        if group_status:
            entry["group_status"] = group_status
        if label:
            entry["label"] = label
        if cleaned_cmd:
            entry["command"] = cleaned_cmd
        if deps_list:
            entry["dependencies"] = deps_list[:10]
        if enqueue_at:
            entry["enqueue_at"] = enqueue_at
        if isinstance(task.get("start"), str) and task["start"]:
            entry["started_at"] = task["start"]

        discovered.append((_PUEUE_STATUS_PRIORITY[status_name], -tid_num, entry))

    discovered.sort(key=lambda item: (item[0], item[1]))
    return [item[2] for item in discovered[:max_tasks]]


def _merge_external_jobs(
    manual_jobs: list[dict[str, Any]],
    pueue_jobs: list[dict[str, Any]],
) -> list[dict[str, Any]]:
    merged: list[dict[str, Any]] = [dict(j) for j in manual_jobs if isinstance(j, dict)]
    by_id: dict[str, int] = {
        str(j["job_id"]): idx for idx, j in enumerate(merged) if j.get("job_id")
    }
    for pj in pueue_jobs:
        jid = str(pj.get("job_id") or "")
        if jid and jid in by_id:
            existing = merged[by_id[jid]]
            manual_artifact = existing.get("artifact_path")
            existing.update(pj)
            if manual_artifact:
                existing["artifact_path"] = manual_artifact
        else:
            merged.append(pj)
    return merged


def generate_handoff(session: dict[str, Any], stop_reason: str) -> tuple[dict[str, Any], Path]:
    """Generate a 100% machine-constructed handoff JSON (zero model-written prose)."""
    cwd = session.get("cwd") or os.getcwd()
    repo_root, branch = resolve_repo_info(cwd)

    # Inherit verbatim root user requirements if chained from a prior handoff
    prior = load_latest_handoff(repo_root, branch)
    prior_inputs: list[dict[str, Any]] = []
    chain_depth = 1
    if prior and session.get("resumed_from_handoff_id") == prior.get("handoff_id"):
        prior_inputs = list(prior.get("user_inputs") or [])
        chain_depth = int(prior.get("chain_depth", 1)) + 1

    seen_texts = {item.get("raw_text") for item in prior_inputs}
    merged_inputs = list(prior_inputs)
    for item in session.get("user_inputs") or []:
        txt = item.get("raw_text", "")
        if txt and txt not in seen_texts:
            merged_inputs.append(item)
            seen_texts.add(txt)

    req_blob = "\n".join(str(i.get("raw_text", "")) for i in merged_inputs)
    repo_state = collect_repo_state(repo_root, session.get("base_commit"), req_blob)
    current_tree_sha = repo_state["workspace_tree_sha256"]

    # Touch map sorted by edits then read count (no rationale text)
    touched_raw: dict[str, dict[str, Any]] = session.get("touched_files") or {}
    touched_list = sorted(
        (
            {
                "path": path,
                "reads": int(meta.get("reads", 0)),
                "line_ranges": list(meta.get("line_ranges", []))[:6],
                "edited": bool(meta.get("edited", False)),
            }
            for path, meta in touched_raw.items()
            if not is_excluded_non_deliverable(path, req_blob)
        ),
        key=lambda x: (not x["edited"], -x["reads"], x["path"]),
    )[:20]

    # Mark stale check receipts whenever workspace digest moved after execution
    check_receipts = []
    for rec in (session.get("check_receipts") or [])[-15:]:
        rec_copy = dict(rec)
        rec_copy["stale"] = bool(rec.get("input_tree_sha256") != current_tree_sha)
        check_receipts.append(rec_copy)

    failed_commands = list((session.get("failed_commands") or [])[-10:])
    manual_jobs = list(session.get("running_external_jobs") or [])
    pueue_jobs = collect_pueue_jobs(repo_root)
    running_jobs = _merge_external_jobs(manual_jobs, pueue_jobs)

    # Mechanical open items (strictly enumerated, zero speculative hypotheses)
    open_items: list[dict[str, Any]] = []
    if not check_receipts and repo_state["changed_files_sha256"]:
        open_items.append({"kind": "UNVERIFIED_CHANGES", "detail": "changed_files_present_without_check_receipt"})
    elif check_receipts and all(r.get("stale") for r in check_receipts):
        open_items.append({"kind": "STALE_CHECKS", "detail": "files_modified_after_last_check"})
    for r in check_receipts:
        if not r.get("stale") and r.get("exit_code", 0) != 0:
            open_items.append({"kind": "FAILING_CHECK", "cmd": r.get("cmd"), "exit_code": r.get("exit_code")})
    for job in running_jobs:
        jstatus = str(job.get("status") or "").lower()
        if jstatus == "running":
            open_items.append({"kind": "RUNNING_JOB", "job_id": job.get("job_id"), "artifact_path": job.get("artifact_path")})
        elif jstatus in ("queued", "paused", "stashed"):
            open_items.append(
                {
                    "kind": "QUEUED_JOB",
                    "job_id": job.get("job_id"),
                    "status": jstatus,
                    "artifact_path": job.get("artifact_path"),
                }
            )

    now_iso = datetime.now(timezone.utc).astimezone().isoformat(timespec="seconds")
    handoff_id = f"hf_{datetime.now().strftime('%Y%m%d_%H%M%S')}_{hashlib.sha256(f'{time.time_ns()}:{repo_root}'.encode()).hexdigest()[:6]}"

    handoff: dict[str, Any] = {
        "schema_version": 1,
        "handoff_id": handoff_id,
        "created_at": now_iso,
        "chain_depth": chain_depth,
        "source_harness": session.get("harness", "unknown"),
        "source_session_id": session.get("session_id", "unknown"),
        "stop_reason": stop_reason,
        "user_inputs": merged_inputs,
        "repo_state": repo_state,
        "touched_files": touched_list,
        "command_ledger": {
            "check_receipts": check_receipts,
            "failed_commands": failed_commands,
            "running_external_jobs": running_jobs,
        },
        "open_items": open_items,
        "audit_receipt": session.get("latest_audit_receipt"),
    }
    saved_path = save_handoff(repo_root, branch, handoff)
    return handoff, saved_path


def render_resume_markdown(handoff: dict[str, Any]) -> str:
    """Render a zero-bias factual handoff sheet for starting a fresh session."""
    lines: list[str] = [
        f"# Clean Session Handoff (`{handoff.get('handoff_id')}`)",
        "",
        "> この引き継ぎはホスト側で機械生成された客観事実のみを含みます。旧セッションの推測・方針・次アクション提案は一切含まれていません。実コードと以下の事実からゼロベースで判断してください。",
        "",
        "## 1. ユーザーの元要件（原文・未編集）",
    ]
    user_inputs = handoff.get("user_inputs") or []
    if user_inputs:
        for i, item in enumerate(user_inputs, 1):
            lines.append(f"- **u{i}** ({item.get('timestamp', '')}): {item.get('raw_text', '')}")
    else:
        lines.append("- （記録なし：ユーザーへ元要件を確認してください）")

    rs = handoff.get("repo_state") or {}
    lines.extend([
        "",
        "## 2. リポジトリ状態（採取時点スナップショット）",
        f"- Root: `{rs.get('repo_root', '')}` / Branch: `{rs.get('branch', '')}`",
        f"- Base: `{rs.get('base_commit', '')[:12]}` / HEAD: `{rs.get('head_commit', '')[:12]}` / Tree SHA: `{rs.get('workspace_tree_sha256', '')[:12]}`",
        f"- 停止理由: `{handoff.get('stop_reason', '')}` (chain_depth={handoff.get('chain_depth', 1)})",
    ])
    status_lines = rs.get("status_porcelain") or []
    if status_lines:
        lines.append("```text")
        lines.extend(status_lines[:40])
        lines.append("```")

    touched = handoff.get("touched_files") or []
    if touched:
        lines.extend(["", "## 3. 参照・編集されたファイル（機械集計）"])
        for t in touched[:15]:
            flag = "edited" if t.get("edited") else f"read x{t.get('reads', 0)}"
            rng = f" lines={','.join(t['line_ranges'])}" if t.get("line_ranges") else ""
            lines.append(f"- `{t['path']}` ({flag}{rng})")

    ledger = handoff.get("command_ledger") or {}
    checks = ledger.get("check_receipts") or []
    if checks:
        lines.extend(["", "## 4. 検証コマンド実行記録"])
        for c in checks:
            freshness = "STALE（実行後にファイル変更あり）" if c.get("stale") else "CURRENT"
            lines.append(f"- `{c.get('cmd')}` -> exit `{c.get('exit_code')}` [{freshness}]")
            tail = c.get("stderr_tail") or []
            if tail and c.get("exit_code", 0) != 0:
                lines.append(f"  - tail: `{' | '.join(tail[-2:])[:220]}`")

    failed = ledger.get("failed_commands") or []
    if failed:
        lines.extend(["", "## 5. 直近の非ゼロ終了コマンド（行き止まり事実）"])
        for fcmd in failed[-5:]:
            lines.append(f"- `{fcmd.get('cmd')}` -> exit `{fcmd.get('exit_code')}`")

    jobs = ledger.get("running_external_jobs") or []
    if jobs:
        lines.extend(["", "## 6. 継続中の外部ジョブ"])
        for j in jobs:
            parts = [f"`{j.get('job_id')}`", f"status=`{j.get('status')}`"]
            if j.get("group"):
                grp = str(j["group"])
                gstat = j.get("group_status")
                if gstat and str(gstat).lower() != "running":
                    grp = f"{grp} ({gstat})"
                parts.append(f"group=`{grp}`")
            if j.get("label"):
                parts.append(f"label=`{j['label']}`")
            if j.get("dependencies"):
                parts.append(f"deps=`{j['dependencies']}`")
            if j.get("enqueue_at"):
                parts.append(f"enqueue_at=`{j['enqueue_at']}`")
            if j.get("artifact_path"):
                parts.append(f"artifact=`{j['artifact_path']}`")
            lines.append("- " + " ".join(parts))
            if j.get("command"):
                lines.append(f"  - cmd: `{str(j['command'])[:180]}`")

    open_items = handoff.get("open_items") or []
    if open_items:
        lines.extend(["", "## 7. 機械判定された未完了状態"])
        for oi in open_items:
            detail = oi.get("detail") or oi.get("cmd") or oi.get("job_id")
            if oi.get("kind") == "QUEUED_JOB" and oi.get("status"):
                detail = f"{detail} ({oi['status']})"
            lines.append(f"- `{oi.get('kind')}`: {detail}")

    audit = handoff.get("audit_receipt")
    if isinstance(audit, dict):
        lines.extend(["", f"## 8. 成果物限定・第三者チェック結果 (`{audit.get('verdict')}`)"])
        findings = audit.get("findings") or []
        if not findings:
            lines.append("- 指摘なし")
        else:
            for fd in findings:
                lines.append(
                    f"- [{fd.get('code')}] `{fd.get('location')}` ({fd.get('requirement_ref')}): {fd.get('observed_fact')}"
                )

    return "\n".join(lines) + "\n"
