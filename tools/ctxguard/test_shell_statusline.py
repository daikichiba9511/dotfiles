"""Check compact Claude Code and agy output against isolated session state."""

import json
import os
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

SOURCE = Path(__file__).resolve().parent
ROOT = SOURCE.parents[1]
SCRIPTS = {
    "claude": ROOT / "private_dot_claude/executable_statusline.sh",
    "agy": ROOT / "private_dot_gemini/antigravity-cli/executable_statusline.sh",
}


class ShellStatuslineTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.home = Path(directory.name)
        self.repo = self.home / "work" / "my project"
        subprocess.run(["git", "init", "-q", "-b", "main", self.repo], check=True)
        self.env = dict(os.environ, HOME=directory.name, CLAUDE_CODE_EFFORT_LEVEL="")
        self.payload = {
            "workspace": {"current_dir": str(self.repo)},
            "model": {"display_name": "Model"},
            "context_window": {"used_percentage": 25},
        }

    def render(self, harness):
        output = subprocess.check_output(
            ["bash", SCRIPTS[harness]],
            input=json.dumps(self.payload),
            text=True,
            cwd=self.home,
            env=self.env,
        )
        return re.sub(r"\033\[[0-9;]*m", "", output).rstrip("\n")

    def test_claude_keeps_zero_limits_and_uses_workspace_branch(self):
        self.payload.update(
            effort={"level": "high"},
            rate_limits={
                "five_hour": {"used_percentage": 0},
                "seven_day": {"used_percentage": 100},
            },
        )
        self.assertEqual(
            self.render("claude"), "Model high my project main ctx 75% 5h 100% 7d 0%"
        )

    def test_agy_preserves_mode_dirty_branch_and_active_tasks(self):
        self.payload.update(
            model={"display_name": "Model (High)", "effort": "high"},
            cycle_mode="plan",
            vcs={"branch": "feature", "dirty": True},
            quota={
                "gemini-weekly": {"remaining_fraction": 0.65},
                "hidden": {"remaining_fraction": 0.5, "disabled": True},
            },
            subagents=[{"status": "running"}, {"status": "completed"}],
            task_count=2,
            sandbox={"enabled": True},
        )
        self.assertEqual(
            self.render("agy"),
            "Model (High) (plan) my project feature* ctx 75% 7d 65% sub:1 bg:2 sb",
        )

    def test_missing_context_and_exhausted_context_are_distinct(self):
        for harness in SCRIPTS:
            self.payload["context_window"] = {}
            self.assertEqual(self.render(harness), "Model my project main")
            self.payload["context_window"] = {"remaining_percentage": 0}
            self.assertEqual(self.render(harness), "Model my project main ctx 0%")

    def test_low_remaining_context_does_not_invert_ctxguard_usage(self):
        guard = self.home / ".local/bin/ctxguard"
        guard.parent.mkdir(parents=True)
        subprocess.run(["go", "build", "-o", guard, "."], cwd=SOURCE, check=True)
        config = self.home / "config.json"
        config.write_text(
            '{"thresholds":{"max_compactions":0,"warn_ctx_pct":60,"lock_ctx_pct":84}}'
        )
        self.env.update(
            CTXGUARD_STATE_DIR=str(self.home / "state"),
            CTXGUARD_CONFIG=str(config),
        )
        self.payload["context_window"] = {"used_percentage": 81}
        for harness, field in (("claude", "session_id"), ("agy", "conversationId")):
            self.payload[field] = harness
            event = {field: harness, "cwd": str(self.repo)}
            self.render(harness)
            subprocess.run(
                [guard, "hook", harness, "PostToolUse"],
                input=json.dumps(event),
                text=True,
                env=self.env,
                stdout=subprocess.PIPE,
                check=True,
            )
            self.assertEqual(
                self.render(harness), "Model my project main ctx 19% [WARN(0m)]"
            )
            del self.payload[field]
