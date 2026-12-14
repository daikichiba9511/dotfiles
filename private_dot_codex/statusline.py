"""Codex footer with the displayed thread's ctxguard badge (stdio MCP)."""

import json
import subprocess
import sys
from pathlib import Path

URI = "ui://ctxguard-statusline/footer"
TOOL = {
    "name": "statusline",
    "title": "Codex + ctxguard",
    "description": "Show Codex usage and the current thread's ctxguard status.",
    "inputSchema": {"type": "object", "properties": {}},
    "_meta": {
        "openai/ui": {"entrypoints": [{"type": "statusline", "resourceUri": URI}]}
    },
}


def command_output(args, *, stdin=""):
    # Both fields are optional. A slow filesystem must not stall the footer.
    try:
        result = subprocess.run(
            args,
            check=False,
            input=stdin,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            text=True,
            errors="replace",
            timeout=0.5,
        )
    except (OSError, subprocess.TimeoutExpired):
        return ""
    return result.stdout.strip() if result.returncode == 0 else ""


def text(value, color):
    return {"type": "text", "props": {"color": color}, "children": [value]}


def guard_badge(thread_id):
    badge = command_output(
        [Path.home() / ".local/bin/ctxguard", "statusline-tap", "codex"],
        stdin=json.dumps({"session_id": thread_id}),
    )
    if not badge:
        return None
    color = "status-metadata"
    if badge.startswith(("LOCK", "HANDOFF")):
        color = "red"
    elif badge.startswith(("WARN", "DRAIN")):
        color = "yellow"
    return text(f"[{badge}]", color)


def usage_limits(account):
    for limit in account.get("rate_limits", []):
        if limit["limit_id"] != "codex":
            continue
        for key, default_minutes in (
            ("primary_limit", 300),
            ("secondary_limit", 10080),
        ):
            window = limit.get(key)
            if not window:
                continue
            minutes = window.get("window_minutes") or default_minutes
            label = {300: "5h", 10080: "7d"}.get(minutes, f"{minutes}m")
            remaining = max(0, 100 - window["used_percent"])
            yield text(f"{label} {remaining:.0f}%", "status-limit")


def render(state):
    """Return the UI tree for this resource read's thread."""
    thread = state.get("thread", {})
    model = thread.get("model", {})
    parts = [
        model.get("display_name") or "Codex",
        model.get("reasoning_level"),
        model.get("service_tier_display_name"),
    ]
    children = [text(" ".join(filter(None, parts)), "status-model")]
    if cwd := thread.get("workspace", {}).get("cwd"):
        path = Path(cwd)
        directory = "~" if path == Path.home() else path.name or str(path)
        children.append(text(directory, "status-path"))
        branch = command_output(
            ["git", "--no-optional-locks", "-C", cwd, "branch", "--show-current"]
        )
        if branch:
            children.append(text(branch, "status-branch"))

    used = thread.get("usage", {}).get("context", {}).get("used_percentage")
    if used is not None:
        children.append(text(f"ctx {max(0, 100 - used):.0f}%", "status-usage"))
    if thread.get("id") and (badge := guard_badge(thread["id"])):
        children.append(badge)
    children.extend(usage_limits(state.get("account", {})))
    return {
        "type": "row",
        "props": {"gap": 2, "rowGap": 0, "wrap": "wrap"},
        "children": children,
    }


def respond(method, params):
    if method == "initialize":
        return {
            "protocolVersion": "2025-06-18",
            "capabilities": {"tools": {}, "resources": {}},
            "serverInfo": {"name": "ctxguard-statusline", "version": "1.0"},
        }
    if method == "ping":
        return {}
    if method == "tools/list":
        return {"tools": [TOOL]}
    if method == "tools/call":
        if params.get("name") != TOOL["name"]:
            raise ValueError("Unknown tool name")
        return {
            "content": [{"type": "text", "text": f"The statusline resource is {URI}."}]
        }
    if method == "resources/list":
        return {
            "resources": [
                {"name": "footer", "uri": URI, "mimeType": "application/json"}
            ]
        }
    if method == "resources/templates/list":
        return {"resourceTemplates": []}
    if method == "resources/read":
        if params.get("uri") != URI:
            raise ValueError("Unknown resource URI")
        state = params.get("_meta", {}).get("com.openai/codex-statusline-state", {})
        return {
            "contents": [
                {
                    "uri": URI,
                    "mimeType": "application/json",
                    "text": json.dumps(render(state), ensure_ascii=False),
                }
            ]
        }
    raise KeyError(method)


def main():
    for line in sys.stdin.buffer:
        reply = {"jsonrpc": "2.0", "id": None}
        try:
            request = json.loads(line)
            if not isinstance(request, dict) or not isinstance(
                request.get("method"), str
            ):
                reply["error"] = {"code": -32600, "message": "Invalid request"}
            elif "id" not in request:
                continue
            else:
                reply["id"] = request["id"]
                reply["result"] = respond(request["method"], request.get("params", {}))
        except json.JSONDecodeError:
            reply["error"] = {"code": -32700, "message": "Parse error"}
        except KeyError:
            reply["error"] = {"code": -32601, "message": "Method not found"}
        except (TypeError, ValueError, AttributeError):
            reply["error"] = {"code": -32602, "message": "Invalid parameters"}
        print(json.dumps(reply), flush=True)


if __name__ == "__main__":
    main()
