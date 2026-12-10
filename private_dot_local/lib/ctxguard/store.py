"""File-locked atomic JSON state store outside target repositories."""

from __future__ import annotations

import contextlib
import fcntl
import hashlib
import json
import os
import re
import tempfile
import time
from pathlib import Path
from typing import Any, Iterator

from .config import get_state_dir

_SAFE_ID_RE = re.compile(r"[^A-Za-z0-9._-]+")


def sanitize_id(raw: str) -> str:
    cleaned = _SAFE_ID_RE.sub("_", raw.strip())
    return cleaned[:120] or "unknown"


def workspace_key(repo_root: str, branch: str) -> str:
    digest = hashlib.sha256(repo_root.encode("utf-8")).hexdigest()[:12]
    safe_branch = sanitize_id(branch or "detached")[:40]
    return f"{digest}--{safe_branch}"


def _atomic_write_json(path: Path, data: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(dir=str(path.parent), prefix=f".{path.name}.", suffix=".tmp")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(data, f, ensure_ascii=False, indent=2)
            f.write("\n")
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp_name, path)
    except Exception:
        with contextlib.suppress(OSError):
            os.unlink(tmp_name)
        raise


def _read_json(path: Path) -> dict[str, Any] | None:
    if not path.is_file():
        return None
    try:
        with path.open("r", encoding="utf-8") as f:
            data = json.load(f)
        return data if isinstance(data, dict) else None
    except (OSError, json.JSONDecodeError):
        return None


@contextlib.contextmanager
def locked_json(path: Path) -> Iterator[dict[str, Any]]:
    """Acquire an exclusive flock around a JSON file and atomically persist edits."""
    path.parent.mkdir(parents=True, exist_ok=True)
    lock_path = path.parent / f".{path.name}.lock"
    with lock_path.open("a+", encoding="utf-8") as lock_file:
        fcntl.flock(lock_file.fileno(), fcntl.LOCK_EX)
        try:
            data = _read_json(path) or {}
            yield data
            _atomic_write_json(path, data)
        finally:
            fcntl.flock(lock_file.fileno(), fcntl.LOCK_UN)


def session_path(harness: str, session_id: str) -> Path:
    return get_state_dir() / "sessions" / f"{sanitize_id(harness)}-{sanitize_id(session_id)}.json"


def statusline_cache_path(harness: str, session_id: str) -> Path:
    return get_state_dir() / "statusline" / f"{sanitize_id(harness)}-{sanitize_id(session_id)}.json"


def workspace_dir(repo_root: str, branch: str) -> Path:
    return get_state_dir() / "workspaces" / workspace_key(repo_root, branch)


def latest_handoff_path(repo_root: str, branch: str) -> Path:
    return workspace_dir(repo_root, branch) / "latest_handoff.json"


def save_handoff(repo_root: str, branch: str, handoff: dict[str, Any]) -> Path:
    ws_dir = workspace_dir(repo_root, branch)
    handoff_id = sanitize_id(str(handoff.get("handoff_id", f"hf_{int(time.time())}")))
    hist_path = ws_dir / "history" / f"{handoff_id}.json"
    _atomic_write_json(hist_path, handoff)
    latest = ws_dir / "latest_handoff.json"
    _atomic_write_json(latest, handoff)
    return latest


def load_latest_handoff(repo_root: str, branch: str) -> dict[str, Any] | None:
    return _read_json(latest_handoff_path(repo_root, branch))


def save_audit_verdict(audit_id: str, verdict: dict[str, Any]) -> Path:
    path = get_state_dir() / "audits" / sanitize_id(audit_id) / "verdict.json"
    _atomic_write_json(path, verdict)
    return path


def load_statusline_cache(harness: str, session_id: str, max_age_seconds: float = 90.0) -> dict[str, Any] | None:
    data = _read_json(statusline_cache_path(harness, session_id))
    if not data:
        return None
    ts = data.get("updated_at")
    if isinstance(ts, (int, float)) and (time.time() - ts) <= max_age_seconds:
        return data
    return None


def write_statusline_cache(harness: str, session_id: str, payload: dict[str, Any]) -> None:
    path = statusline_cache_path(harness, session_id)
    payload = dict(payload)
    payload["updated_at"] = time.time()
    _atomic_write_json(path, payload)


def append_metric(record: dict[str, Any]) -> None:
    path = get_state_dir() / "metrics.jsonl"
    path.parent.mkdir(parents=True, exist_ok=True)
    lock_path = path.parent / ".metrics.jsonl.lock"
    with lock_path.open("a+", encoding="utf-8") as lock_file:
        fcntl.flock(lock_file.fileno(), fcntl.LOCK_EX)
        try:
            with path.open("a", encoding="utf-8") as f:
                f.write(json.dumps(record, ensure_ascii=False) + "\n")
                f.flush()
        finally:
            fcntl.flock(lock_file.fileno(), fcntl.LOCK_UN)


def list_sessions(cwd_filter: str | None = None) -> list[dict[str, Any]]:
    sessions_dir = get_state_dir() / "sessions"
    if not sessions_dir.is_dir():
        return []
    results: list[dict[str, Any]] = []
    norm_filter = os.path.realpath(cwd_filter) if cwd_filter else None
    for p in sorted(sessions_dir.glob("*.json"), key=lambda x: x.stat().st_mtime, reverse=True):
        data = _read_json(p)
        if not data:
            continue
        if norm_filter:
            scwd = data.get("cwd") or data.get("repo_root") or ""
            if scwd and os.path.realpath(scwd) != norm_filter:
                continue
        results.append(data)
    return results


def load_session(harness: str, session_id: str) -> dict[str, Any] | None:
    return _read_json(session_path(harness, session_id))
