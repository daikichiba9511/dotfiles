"""Behavior tests for ctxguard across Codex, Claude Code, and Antigravity."""

from __future__ import annotations

import io
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

LIB_DIR = Path(__file__).resolve().parents[2]
if str(LIB_DIR) not in sys.path:
    sys.path.insert(0, str(LIB_DIR))

from ctxguard.adapters import agy, claude, codex  # noqa: E402
from ctxguard.auditor import build_cleanroom_packet  # noqa: E402
from ctxguard.cli import main as cli_main  # noqa: E402
from ctxguard.core import handle_normalized_event  # noqa: E402
from ctxguard.handoff import generate_handoff, render_resume_markdown, sanitize_command  # noqa: E402
from ctxguard.store import load_latest_handoff, load_session, locked_json, session_path  # noqa: E402


def _init_temp_git_repo(base: Path) -> Path:
    repo = base / "repo"
    repo.mkdir()
    subprocess.run(["git", "-C", str(repo), "init", "-q"], check=True)
    subprocess.run(["git", "-C", str(repo), "config", "user.email", "test@example.com"], check=True)
    subprocess.run(["git", "-C", str(repo), "config", "user.name", "Tester"], check=True)
    (repo / "src").mkdir()
    (repo / "src" / "auth.py").write_text("def verify(x):\n    return x > 0\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "."], check=True)
    subprocess.run(["git", "-C", str(repo), "commit", "-q", "-m", "initial commit"], check=True)
    return repo


class CtxGuardTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="ctxguard-test-"))
        self.state_dir = self.tmp / "state"
        self.cfg_path = self.tmp / "config.json"
        self.cfg_path.write_text(
            json.dumps(
                {
                    "thresholds": {
                        "warn_ctx_pct": 55,
                        "lock_ctx_pct": 70,
                        "warn_ctx_tokens": 120000,
                        "lock_ctx_tokens": 160000,
                        "warn_active_minutes": 50,
                        "lock_active_minutes": 65,
                        "warn_tool_calls": 120,
                        "lock_tool_calls": 150,
                        "active_gap_cap_seconds": 300,
                        "extend_active_minutes": 15,
                        "extend_tool_calls": 30,
                        "lock_on_compaction": True,
                    }
                }
            ),
            encoding="utf-8",
        )
        self.old_env = {
            k: os.environ.get(k)
            for k in (
                "CTXGUARD_STATE_DIR",
                "CTXGUARD_CONFIG",
                "CTXGUARD_ROLE",
                "CTXGUARD_DEPTH",
                "CTXGUARD_PUEUE_BIN",
                "XDG_DATA_HOME",
            )
        }
        os.environ["CTXGUARD_STATE_DIR"] = str(self.state_dir)
        os.environ["CTXGUARD_CONFIG"] = str(self.cfg_path)
        os.environ["CTXGUARD_PUEUE_BIN"] = ""
        os.environ.pop("CTXGUARD_ROLE", None)
        os.environ.pop("CTXGUARD_DEPTH", None)
        self.repo = _init_temp_git_repo(self.tmp)

    def tearDown(self) -> None:
        for k, v in self.old_env.items():
            if v is None:
                os.environ.pop(k, None)
            else:
                os.environ[k] = v
        shutil.rmtree(self.tmp, ignore_errors=True)

    def test_agy_warn_once_and_1m_absolute_token_lock(self) -> None:
        """1M model at 16% (160k tokens) must still WARN once at 120k and LOCK at 160k."""
        tr = self.tmp / "agy_transcript.jsonl"
        tr.write_text(json.dumps({"created_at": "2026-12-10T01:00:00Z", "input_tokens": 125000}) + "\n", encoding="utf-8")
        # statusLine reports 12.5% (1M window) — absolute token cap MUST still trigger WARN!
        agy.statusline_tap({"conversationId": "conv-1", "context_window": {"used_percentage": 12.5}})

        out1 = io.StringIO()
        with redirect_stdout(out1):
            rc1 = agy.run_hook(
                "PreInvocation",
                {"conversationId": "conv-1", "cwd": str(self.repo), "transcriptPath": str(tr), "lastUserInput": "Fix auth"},
            )
        self.assertEqual(rc1, 0)
        res1 = json.loads(out1.getvalue())
        self.assertIn("injectSteps", res1)
        self.assertIn("WARN", res1["injectSteps"][0]["systemMessage"]["systemMessage"])

        # Second invocation at same level must NOT inject again (prevents injectSteps bloat)
        out2 = io.StringIO()
        with redirect_stdout(out2):
            agy.run_hook(
                "PreInvocation",
                {"conversationId": "conv-1", "cwd": str(self.repo), "transcriptPath": str(tr), "lastUserInput": "Fix auth"},
            )
        self.assertEqual(json.loads(out2.getvalue()), {})

        # Cross 160k tokens -> LOCKED + terminate + mechanical handoff
        with tr.open("a", encoding="utf-8") as f:
            f.write(json.dumps({"created_at": "2026-12-10T01:05:00Z", "input_tokens": 165000}) + "\n")
        out3 = io.StringIO()
        with redirect_stdout(out3):
            agy.run_hook(
                "PreInvocation",
                {"conversationId": "conv-1", "cwd": str(self.repo), "transcriptPath": str(tr), "lastUserInput": "Continue"},
            )
        res3 = json.loads(out3.getvalue())
        self.assertEqual(res3.get("terminationBehavior"), "terminate")

        # Subsequent PreToolUse must be denied
        out4 = io.StringIO()
        with redirect_stdout(out4):
            agy.run_hook(
                "PreToolUse",
                {"conversationId": "conv-1", "cwd": str(self.repo), "toolCall": {"name": "edit_file", "args": {"Path": "src/auth.py"}}},
            )
        self.assertEqual(json.loads(out4.getvalue())["decision"], "deny")

        # Mechanical handoff saved with raw user input and zero model prose
        hf = load_latest_handoff(os.path.realpath(str(self.repo)), "master") or load_latest_handoff(os.path.realpath(str(self.repo)), "main")
        self.assertIsNotNone(hf)
        self.assertEqual(hf["user_inputs"][0]["raw_text"], "Fix auth")
        self.assertNotIn("model_facts", hf)
        self.assertNotIn("next_steps", hf)

    def test_claude_precompact_locks_and_blocks(self) -> None:
        err = io.StringIO()
        with redirect_stderr(err):
            rc = claude.run_hook("PreCompact", {"session_id": "cl-1", "cwd": str(self.repo)})
        self.assertEqual(rc, 2)
        self.assertIn("compaction_detected", err.getvalue())

        # Next PreToolUse must also be blocked (exit 2)
        err2 = io.StringIO()
        with redirect_stderr(err2):
            rc2 = claude.run_hook("PreToolUse", {"session_id": "cl-1", "cwd": str(self.repo), "tool_name": "Bash", "tool_input": {"command": "ls"}})
        self.assertEqual(rc2, 2)

    def test_codex_token_count_and_deny_schema(self) -> None:
        tr = self.tmp / "rollout-codex-1.jsonl"
        tr.write_text(
            json.dumps(
                {
                    "timestamp": "2026-12-10T01:00:00Z",
                    "type": "event_msg",
                    "payload": {
                        "type": "token_count",
                        "info": {
                            "last_token_usage": {"input_tokens": 182000, "cached_input_tokens": 100000, "output_tokens": 1200, "total_tokens": 183200},
                            "model_context_window": 258400,
                        },
                    },
                }
            )
            + "\n",
            encoding="utf-8",
        )
        out = io.StringIO()
        with redirect_stdout(out):
            rc = codex.run_hook(
                "PreToolUse",
                {"session_id": "cdx-1", "cwd": str(self.repo), "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "pytest"}},
            )
        self.assertEqual(rc, 0)
        res = json.loads(out.getvalue())
        self.assertEqual(res["hookSpecificOutput"]["permissionDecision"], "deny")

    def test_overnight_idle_capped_and_extend_only_adds_time(self) -> None:
        handle_normalized_event(harness="claude", event="session_start", session_id="idle-1", cwd=str(self.repo))
        # Simulate 12 hours idle gap -> must add at most 300s (5 minutes), NOT lock!
        with locked_json(session_path("claude", "idle-1")) as sess:
            sess["last_event_at"] = time.time() - (12 * 3600)
        dec = handle_normalized_event(harness="claude", event="user_prompt", session_id="idle-1", cwd=str(self.repo), prompt_text="Good morning")
        self.assertEqual(dec.action, "allow")
        sess = load_session("claude", "idle-1")
        self.assertLessEqual(sess["active_seconds"], 301.0)

        # Push active_seconds to 55 min (WARNED), run human extend -> adds +15m (lock at 80m)
        with locked_json(session_path("claude", "idle-1")) as s:
            s["active_seconds"] = 55 * 60
        dec_warn = handle_normalized_event(harness="claude", event="user_prompt", session_id="idle-1", cwd=str(self.repo), prompt_text="Almost done")
        self.assertEqual(dec_warn.action, "warn_once")

        out = io.StringIO()
        with redirect_stdout(out):
            cli_main(["extend", "--session", "claude:idle-1"])
        self.assertIn("+15m", out.getvalue())
        self.assertIn("Remaining until lock:", out.getvalue())
        self.assertIn("active=25.0m left (55.0/80m)", out.getvalue())

        # At 70 min (past 65m default, under 80m extended) -> still allowed!
        with locked_json(session_path("claude", "idle-1")) as s:
            s["active_seconds"] = 70 * 60
        dec_ok = handle_normalized_event(harness="claude", event="pre_tool", session_id="idle-1", cwd=str(self.repo), tool_name="Read", tool_input={"file_path": "src/auth.py"})
        self.assertEqual(dec_ok.action, "allow")

        # Token cap (160k) is NOT extended -> still locks immediately!
        with locked_json(session_path("claude", "idle-1")) as s:
            s["ctx_tokens"] = 161000
        dec_lock = handle_normalized_event(harness="claude", event="pre_tool", session_id="idle-1", cwd=str(self.repo), tool_name="Read", tool_input={"file_path": "src/auth.py"})
        self.assertEqual(dec_lock.action, "deny")

    def test_history_block_reflect_exemption_and_agy_current_artifacts(self) -> None:
        home = str(Path.home())
        # Normal session reading old Claude transcript -> DENIED
        d1 = handle_normalized_event(
            harness="claude",
            event="pre_tool",
            session_id="hist-1",
            cwd=str(self.repo),
            tool_name="Read",
            tool_input={"file_path": f"{home}/.claude/projects/foo/old.jsonl"},
        )
        self.assertEqual(d1.action, "deny")

        # Agent attempting ctxguard extend -> DENIED
        d_ext = handle_normalized_event(
            harness="claude",
            event="pre_tool",
            session_id="hist-1",
            cwd=str(self.repo),
            tool_name="Bash",
            tool_input={"command": "ctxguard extend"},
        )
        self.assertEqual(d_ext.action, "deny")

        # Human explicitly invokes /reflect -> temporary read-only access ALLOWED
        handle_normalized_event(
            harness="claude",
            event="user_prompt",
            session_id="hist-1",
            cwd=str(self.repo),
            prompt_text="/reflect このセッションを振り返って",
        )
        d2 = handle_normalized_event(
            harness="claude",
            event="pre_tool",
            session_id="hist-1",
            cwd=str(self.repo),
            tool_name="Read",
            tool_input={"file_path": f"{home}/.claude/projects/foo/old.jsonl"},
        )
        self.assertEqual(d2.action, "allow")

        # Antigravity: current conversation non-log artifact ALLOWED, own transcript DENIED, other conv DENIED
        d_art = handle_normalized_event(
            harness="agy",
            event="pre_tool",
            session_id="agy-cur",
            cwd=str(self.repo),
            tool_name="read_file",
            tool_input={"Path": f"{home}/.gemini/antigravity-cli/brain/agy-cur/spec.md"},
        )
        self.assertEqual(d_art.action, "allow")
        d_own_tr = handle_normalized_event(
            harness="agy",
            event="pre_tool",
            session_id="agy-cur",
            cwd=str(self.repo),
            tool_name="read_file",
            tool_input={"Path": f"{home}/.gemini/antigravity-cli/brain/agy-cur/.system_generated/logs/transcript.jsonl"},
        )
        self.assertEqual(d_own_tr.action, "deny")
        d_other = handle_normalized_event(
            harness="agy",
            event="pre_tool",
            session_id="agy-cur",
            cwd=str(self.repo),
            tool_name="read_file",
            tool_input={"Path": f"{home}/.gemini/antigravity-cli/brain/other-conv/spec.md"},
        )
        self.assertEqual(d_other.action, "deny")

    def test_stale_check_receipt_and_command_sanitization(self) -> None:
        self.assertEqual(sanitize_command("pytest -q # model smuggled note: next try B"), "pytest -q")
        self.assertIsNone(sanitize_command("echo 'next step: refactor auth'"))

        # Record passing pytest receipt
        handle_normalized_event(
            harness="claude",
            event="post_tool",
            session_id="st-1",
            cwd=str(self.repo),
            tool_name="Bash",
            tool_input={"command": "pytest -q # secret comment"},
            tool_output={"exit_code": 0, "stderr": ""},
        )
        # Modify code AFTER pytest ran
        (self.repo / "src" / "auth.py").write_text("def verify(x):\n    return False  # broken\n", encoding="utf-8")

        sess = load_session("claude", "st-1")
        hf, _ = generate_handoff(sess, stop_reason="test")
        self.assertEqual(hf["command_ledger"]["check_receipts"][0]["cmd"], "pytest -q")
        self.assertTrue(hf["command_ledger"]["check_receipts"][0]["stale"])
        self.assertTrue(any(oi["kind"] == "STALE_CHECKS" for oi in hf["open_items"]))
        md = render_resume_markdown(hf)
        self.assertIn("STALE", md)

    def test_cleanroom_audit_packet_excludes_memos_git_and_canary(self) -> None:
        canary = "SECRET_OLD_AGENT_RATIONALE_999"
        (self.repo / "src" / "auth.py").write_text(
            "def verify(x):\n    return x >= 0  # type: ignore\n", encoding="utf-8"
        )
        (self.repo / "PLAN.md").write_text(f"# Plan\n{canary}\n", encoding="utf-8")
        (self.repo / "NOTES.md").write_text(f"{canary}\n", encoding="utf-8")
        (self.repo / "RELEASE_PLAN.md").write_text("Explicitly requested release plan\n", encoding="utf-8")
        (self.repo / ".claude").mkdir()
        (self.repo / ".claude" / "scratch.md").write_text(f"{canary}\n", encoding="utf-8")

        base_sha = subprocess.check_output(["git", "-C", str(self.repo), "rev-parse", "HEAD"], text=True).strip()
        _, packet, audit_root = build_cleanroom_packet(
            repo_root=str(self.repo),
            base_commit=base_sha,
            requirements=[{"raw_text": "verify(0) を True にし、RELEASE_PLAN.md を作成して"}],
            test_cmd="python3 -c 'import sys; sys.path.insert(0, \"src\"); import auth; assert auth.verify(0)'",
        )
        try:
            self.assertNotIn(canary, packet["deliverable_diff"])
            self.assertFalse((audit_root / "workspace" / ".git").exists())
            self.assertFalse((audit_root / "workspace" / "PLAN.md").exists())
            self.assertFalse((audit_root / "workspace" / "NOTES.md").exists())
            self.assertFalse((audit_root / "workspace" / ".claude").exists())
            # Explicitly requested RELEASE_PLAN.md MUST be kept
            self.assertTrue((audit_root / "workspace" / "RELEASE_PLAN.md").exists())
            self.assertEqual(packet["independent_test_receipt"]["exit_code"], 0)
            self.assertTrue(any("type: ignore" in c for c in packet["flagged_added_comments_or_suppressions"]))
        finally:
            shutil.rmtree(audit_root, ignore_errors=True)

    def test_auditor_recursion_guard(self) -> None:
        os.environ["CTXGUARD_ROLE"] = "auditor"
        dec = handle_normalized_event(
            harness="claude",
            event="pre_tool",
            session_id="aud-1",
            cwd=str(self.repo),
            tool_name="Bash",
            tool_input={"command": "rm -rf /"},
        )
        self.assertEqual(dec.action, "deny")
        self.assertEqual(dec.state, "AUDITOR")

    def test_launcher_bypasses_broken_path_shim_and_respects_override(self) -> None:
        launcher = Path(__file__).resolve().parents[3] / "bin" / "executable_ctxguard"
        fake_bin = self.tmp / "fake-shims"
        fake_bin.mkdir()
        broken_py = fake_bin / "python3"
        broken_py.write_text("#!/bin/sh\necho 'broken mise shim' >&2\nexit 99\n", encoding="utf-8")
        broken_py.chmod(0o755)

        env = os.environ.copy()
        env["PATH"] = f"{fake_bin}:{env.get('PATH', '')}"
        env.pop("CTXGUARD_PYTHON", None)
        res = subprocess.run(
            [str(launcher), "status"],
            cwd=str(self.repo),
            env=env,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(res.returncode, 0, msg=res.stderr)
        self.assertIn("No ctxguard sessions recorded.", res.stdout)

        # CTXGUARD_PYTHON override takes priority when explicitly configured
        marker_py = fake_bin / "custom-python3"
        marker_py.write_text("#!/bin/sh\necho CUSTOM_PY_USED\n", encoding="utf-8")
        marker_py.chmod(0o755)
        env["CTXGUARD_PYTHON"] = str(marker_py)
        res2 = subprocess.run(
            [str(launcher), "status"],
            cwd=str(self.repo),
            env=env,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(res2.returncode, 0, msg=res2.stderr)
        self.assertEqual(res2.stdout.strip(), "CUSTOM_PY_USED")

    def test_pueue_auto_discovery_filtering_merge_and_fail_open(self) -> None:
        other_repo = self.tmp / "other_repo"
        other_repo.mkdir()
        xdg_data = self.tmp / "xdg_data"
        log_dir = xdg_data / "pueue" / "task_logs"
        log_dir.mkdir(parents=True)
        (log_dir / "102.log").write_text("epoch 1 loss 0.5\n", encoding="utf-8")
        os.environ["XDG_DATA_HOME"] = str(xdg_data)

        pueue_payload = {
            "groups": {
                "gpu": {"status": "Running", "parallel_tasks": 1},
                "analysis": {"status": "Paused", "parallel_tasks": 1},
            },
            "tasks": {
                "101": {
                    "id": 101,
                    "command": "uv run python train.py --fold 0 # smuggled next step: try lr=1e-4",
                    "path": str(self.repo),
                    "group": "gpu",
                    "dependencies": [],
                    "label": "exp010:fold0",
                    "status": "Running",
                    "start": "2026-12-10T10:00:00+09:00",
                },
                "102": {
                    "id": 102,
                    "command": "uv run python eval.py --fold 0",
                    "path": str(self.repo / "src"),
                    "group": "analysis",
                    "dependencies": [101],
                    "label": "exp010:eval",
                    "status": "Queued",
                },
                "103": {
                    "id": 103,
                    "command": "uv run python train.py --fold 1",
                    "path": str(self.repo),
                    "group": "gpu",
                    "dependencies": [],
                    "label": "exp010:fold1-paused",
                    "status": {"Paused": {"start": "2026-12-10T09:00:00+09:00"}},
                },
                "104": {
                    "id": 104,
                    "command": "uv run python submit.py",
                    "path": str(self.repo),
                    "group": "gpu",
                    "dependencies": [102],
                    "label": "exp010:scheduled",
                    "status": {"Stashed": {"enqueue_at": "2026-12-10T18:00:00+09:00"}},
                },
                "105": {
                    "id": 105,
                    "command": "uv run python old_stash.py",
                    "path": str(self.repo),
                    "group": "gpu",
                    "dependencies": [],
                    "label": "old:unscheduled",
                    "status": {"Stashed": {"enqueue_at": None}},
                },
                "106": {
                    "id": 106,
                    "command": "uv run python other_project.py",
                    "path": str(other_repo),
                    "group": "gpu",
                    "dependencies": [],
                    "label": "other:job",
                    "status": "Running",
                },
                "107": {
                    "id": 107,
                    "command": "uv run python done_job.py",
                    "path": str(self.repo),
                    "group": "gpu",
                    "dependencies": [],
                    "label": "done:job",
                    "status": {"Done": "Success"},
                },
            },
        }
        payload_file = self.tmp / "pueue_status.json"
        payload_file.write_text(json.dumps(pueue_payload), encoding="utf-8")

        fake_pueue = self.tmp / "fake_pueue"
        fake_pueue.write_text(
            f"#!/bin/sh\ncat '{payload_file}'\n",
            encoding="utf-8",
        )
        fake_pueue.chmod(0o755)
        os.environ["CTXGUARD_PUEUE_BIN"] = str(fake_pueue)

        handle_normalized_event(
            harness="claude",
            event="user_prompt",
            session_id="pueue-1",
            cwd=str(self.repo),
            prompt_text="exp010 を実行して",
        )
        # Register manual job + override artifact for pueue:101, then upsert status
        with redirect_stdout(io.StringIO()):
            cli_main(["job", "pueue:101", "outputs/exp010/metrics.json", "--status", "queued", "--session", "claude:pueue-1"])
            cli_main(["job", "wandb:run-1", "outputs/exp010/wandb.log", "--status", "running", "--session", "claude:pueue-1"])
            cli_main(["job", "wandb:run-1", "outputs/exp010/wandb.log", "--status", "done", "--session", "claude:pueue-1"])

        sess = load_session("claude", "pueue-1")
        hf, _ = generate_handoff(sess, stop_reason="test_pueue")
        jobs = hf["command_ledger"]["running_external_jobs"]
        by_id = {j["job_id"]: j for j in jobs}

        # Included: manual wandb:run-1 (updated to done), plus pueue 101, 103, 102, 104
        self.assertEqual(set(by_id.keys()), {"wandb:run-1", "pueue:101", "pueue:103", "pueue:102", "pueue:104"})
        self.assertEqual(by_id["wandb:run-1"]["status"], "done")

        # pueue:101 keeps custom artifact_path, gets live status="running", strips smuggled comment
        self.assertEqual(by_id["pueue:101"]["status"], "running")
        self.assertEqual(by_id["pueue:101"]["artifact_path"], "outputs/exp010/metrics.json")
        self.assertEqual(by_id["pueue:101"]["command"], "uv run python train.py --fold 0")
        self.assertNotIn("smuggled", by_id["pueue:101"]["command"])

        # pueue:102 resolves actual log file and paused group status
        self.assertEqual(by_id["pueue:102"]["status"], "queued")
        self.assertEqual(by_id["pueue:102"]["group"], "analysis")
        self.assertEqual(by_id["pueue:102"]["group_status"], "Paused")
        self.assertEqual(by_id["pueue:102"]["dependencies"], [101])
        self.assertEqual(by_id["pueue:102"]["artifact_path"], str(log_dir / "102.log"))

        # pueue:103 falls back to `pueue log 103` when log file doesn't exist
        self.assertEqual(by_id["pueue:103"]["status"], "paused")
        self.assertEqual(by_id["pueue:103"]["artifact_path"], "pueue log 103")

        # pueue:104 (scheduled stashed) kept; 105 (unscheduled), 106 (other repo), 107 (done) excluded
        self.assertEqual(by_id["pueue:104"]["status"], "stashed")
        self.assertEqual(by_id["pueue:104"]["enqueue_at"], "2026-12-10T18:00:00+09:00")

        # Open items contain RUNNING_JOB and QUEUED_JOB
        open_kinds = {(oi["kind"], oi.get("job_id")) for oi in hf["open_items"]}
        self.assertIn(("RUNNING_JOB", "pueue:101"), open_kinds)
        self.assertIn(("QUEUED_JOB", "pueue:102"), open_kinds)
        self.assertIn(("QUEUED_JOB", "pueue:103"), open_kinds)
        self.assertIn(("QUEUED_JOB", "pueue:104"), open_kinds)
        self.assertNotIn(("RUNNING_JOB", "wandb:run-1"), open_kinds)

        # Resume markdown renders group/label/deps/cmd cleanly without smuggled comment
        md = render_resume_markdown(hf)
        self.assertIn("`pueue:101` status=`running` group=`gpu` label=`exp010:fold0`", md)
        self.assertIn("group=`analysis (Paused)`", md)
        self.assertIn("deps=`[101]`", md)
        self.assertIn("cmd: `uv run python train.py --fold 0`", md)
        self.assertNotIn("smuggled", md)

        # Fail-open when pueue exits non-zero
        broken_pueue = self.tmp / "broken_pueue"
        broken_pueue.write_text("#!/bin/sh\necho 'daemon not running' >&2\nexit 1\n", encoding="utf-8")
        broken_pueue.chmod(0o755)
        os.environ["CTXGUARD_PUEUE_BIN"] = str(broken_pueue)
        hf_fail, _ = generate_handoff(sess, stop_reason="test_pueue_fail_open")
        self.assertEqual(
            {j["job_id"] for j in hf_fail["command_ledger"]["running_external_jobs"]},
            {"pueue:101", "wandb:run-1"},
        )


if __name__ == "__main__":
    unittest.main()
