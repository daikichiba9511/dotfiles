"""Exercise the Codex footer over stdio against an isolated ctxguard."""

import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SOURCE = Path(__file__).resolve().parent
PROVIDER = SOURCE.parents[1] / "private_dot_codex/statusline.py"


class CodexStatuslineTest(unittest.TestCase):
    def test_switching_threads_in_one_workspace_uses_each_threads_badge(self):
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)
            guard = home / ".local/bin/ctxguard"
            guard.parent.mkdir(parents=True)
            subprocess.run(["go", "build", "-o", guard, "."], cwd=SOURCE, check=True)
            repo = home / "project"
            subprocess.run(["git", "init", "-q", "-b", "main", repo], check=True)
            config = home / "config.json"
            config.write_text('{"thresholds":{"warn_tool_calls":1}}')
            env = dict(
                os.environ,
                HOME=tmp,
                CTXGUARD_CONFIG=str(config),
                CTXGUARD_STATE_DIR=str(home / "state"),
                CODEX_THREAD_ID="busy",
            )
            for event, session in (("PostToolUse", "busy"), ("SessionStart", "new")):
                subprocess.run(
                    [guard, "hook", "codex", event],
                    input=json.dumps({"session_id": session, "cwd": str(repo)}),
                    env=env,
                    text=True,
                    stdout=subprocess.PIPE,
                    check=True,
                )

            requests = [{"jsonrpc": "2.0", "id": 0, "method": "tools/list"}]
            for thread_id in ("busy", "new", "missing"):
                state = {
                    "thread": {
                        "id": thread_id,
                        "workspace": {"cwd": str(repo)},
                        "model": {"display_name": "gpt", "reasoning_level": "high"},
                        "usage": {"context": {"used_percentage": 25}},
                    },
                    "account": {
                        "rate_limits": [
                            {
                                "limit_id": "codex",
                                "primary_limit": {
                                    "window_minutes": 300,
                                    "used_percent": 12,
                                },
                                "secondary_limit": {
                                    "window_minutes": 10080,
                                    "used_percent": 35,
                                },
                            }
                        ]
                    },
                }
                requests.append(
                    {
                        "jsonrpc": "2.0",
                        "id": thread_id,
                        "method": "resources/read",
                        "params": {
                            "uri": "ui://ctxguard-statusline/footer",
                            "_meta": {"com.openai/codex-statusline-state": state},
                        },
                    }
                )

            output = subprocess.check_output(
                [sys.executable, "-I", "-u", PROVIDER],
                input="".join(json.dumps(r) + "\n" for r in requests),
                text=True,
                env=env,
            )
            tools, *reads = [json.loads(line)["result"] for line in output.splitlines()]
            (tool,) = tools["tools"]
            self.assertEqual(tool["name"], "statusline")
            self.assertEqual(
                tool["_meta"]["openai/ui"]["entrypoints"],
                [
                    {
                        "type": "statusline",
                        "resourceUri": "ui://ctxguard-statusline/footer",
                    },
                ],
            )
            fields = []
            for read in reads:
                (resource,) = read["contents"]
                row = json.loads(resource["text"])
                fields.append([item["children"][0] for item in row["children"]])
            prefix = ["gpt high", "project", "main", "ctx 75%"]
            limits = ["5h 88%", "7d 65%"]
            self.assertEqual(
                fields,
                [
                    [*prefix, "[WARN(0m)]", *limits],
                    [*prefix, "[0m]", *limits],
                    [*prefix, *limits],
                ],
            )
