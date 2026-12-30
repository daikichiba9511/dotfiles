"""Fill in missing settings without replacing application-owned values or hooks."""

import json
import os
from pathlib import Path
import sys
from tempfile import NamedTemporaryFile

import tomlkit


def add_defaults(current, defaults):
    for key, value in defaults.items():
        if key not in current:
            current[key] = value
        elif isinstance(value, dict) and isinstance(current[key], dict):
            add_defaults(current[key], value)


def add_hooks(current, defaults):
    for event, groups in defaults.items():
        existing = current.setdefault(event, [])
        commands = {hook.get("command") for group in existing for hook in group.get("hooks", [])}
        for group in groups:
            missing = [hook for hook in group["hooks"] if hook["command"] not in commands]
            if missing:
                existing.append({**group, "hooks": missing})


def update(path, defaults, *, codec=json, hooks=False):
    original = path.read_text() if path.exists() else ""
    data = codec.loads(original) if original else {}
    if "statusLine" in defaults and "statusLine" in data:
        # Antigravity initializes the provider with empty strings.
        for key, value in defaults["statusLine"].items():
            if data["statusLine"].get(key) == "":
                data["statusLine"][key] = value
    if hooks:
        add_hooks(data.setdefault("hooks", {}), defaults.pop("hooks"))
    add_defaults(data, defaults)
    if original and data == codec.loads(original):
        return
    text = codec.dumps(data) if codec is tomlkit else json.dumps(data, indent=2, ensure_ascii=False) + "\n"
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    with NamedTemporaryFile(mode="w", dir=path.parent, delete=False) as temp:
        temp.write(text)
    os.replace(temp.name, path)


if __name__ == "__main__":
    source = Path(sys.argv[1])
    home = Path.home()
    codex = tomlkit.loads((source / "codex.toml").read_text().replace("@HOME@", str(home)))
    update(home / ".codex/config.toml", codex, codec=tomlkit)
    update(home / ".codex/hooks.json", json.loads((source / "codex-hooks.json").read_text()), hooks=True)
    update(home / ".claude/settings.json", json.loads((source / "claude.json").read_text()), hooks=True)
    update(home / ".gemini/config/hooks.json", json.loads((source / "agy-hooks.json").read_text()))
    update(home / ".gemini/antigravity-cli/settings.json", {
        "$schema": "https://antigravity.google/schemas/v1/settings.json",
        "statusLine": {"type": "command", "command": "~/.gemini/antigravity-cli/statusline.sh"},
    })
