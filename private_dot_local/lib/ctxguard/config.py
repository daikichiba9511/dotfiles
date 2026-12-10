"""Configuration loading and path resolution for ctxguard."""

from __future__ import annotations

import copy
import json
import os
from pathlib import Path
from typing import Any

DEFAULT_CONFIG: dict[str, Any] = {
    "thresholds": {
        "warn_ctx_pct": 60,
        "lock_ctx_pct": 75,
        "warn_ctx_tokens": 200000,
        "lock_ctx_tokens": 280000,
        "warn_active_minutes": 120,
        "lock_active_minutes": 180,
        "warn_tool_calls": 220,
        "lock_tool_calls": 300,
        "active_gap_cap_seconds": 300,
        "extend_active_minutes": 30,
        "extend_tool_calls": 60,
        "lock_on_compaction": True,
    },
    "history_block": {
        "enabled": True,
        "explicit_skill_ttl_seconds": 1200,
        "explicit_skills": ["reflect", "automate-me"],
    },
    "external_jobs": {
        "pueue_enabled": True,
        "pueue_timeout_seconds": 3,
        "pueue_max_tasks": 20,
        "pueue_include_scheduled_stashed": True,
    },
    "auditor": {
        "timeout_seconds": 90,
        "max_packet_chars": 120000,
        "default_test_timeout_seconds": 30,
        "cross_vendor": {
            "claude": {"harness": "codex", "model": "gpt-6.2-astra"},
            "codex": {"harness": "agy", "model": "gemini-4-carbon-high"},
            "agy": {"harness": "codex", "model": "gpt-6.2-astra"},
        },
        "fallback": {"harness": "claude", "model": "sonnet"},
    },
}


def get_config_path() -> Path:
    override = os.environ.get("CTXGUARD_CONFIG")
    if override:
        return Path(override).expanduser()
    xdg_config = os.environ.get("XDG_CONFIG_HOME")
    base = Path(xdg_config).expanduser() if xdg_config else Path.home() / ".config"
    return base / "ctxguard" / "config.json"


def get_state_dir() -> Path:
    override = os.environ.get("CTXGUARD_STATE_DIR")
    if override:
        return Path(override).expanduser()
    xdg_state = os.environ.get("XDG_STATE_HOME")
    base = Path(xdg_state).expanduser() if xdg_state else Path.home() / ".local" / "state"
    return base / "ctxguard"


def _deep_merge(base: dict[str, Any], override: dict[str, Any]) -> dict[str, Any]:
    merged = copy.deepcopy(base)
    for k, v in override.items():
        if isinstance(v, dict) and isinstance(merged.get(k), dict):
            merged[k] = _deep_merge(merged[k], v)
        else:
            merged[k] = v
    return merged


def load_config() -> dict[str, Any]:
    path = get_config_path()
    if not path.is_file():
        return copy.deepcopy(DEFAULT_CONFIG)
    try:
        with path.open("r", encoding="utf-8") as f:
            user_cfg = json.load(f)
        if not isinstance(user_cfg, dict):
            return copy.deepcopy(DEFAULT_CONFIG)
        return _deep_merge(DEFAULT_CONFIG, user_cfg)
    except (OSError, json.JSONDecodeError):
        return copy.deepcopy(DEFAULT_CONFIG)
