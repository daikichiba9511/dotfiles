{ config, lib, pkgs, ... }:

let
  skills = ../private_dot_agents/skills;
  names = lib.attrNames (lib.filterAttrs (_: kind: kind == "directory") (builtins.readDir skills));
  shared = "${config.home.homeDirectory}/.agents/skills";
  python = pkgs.python3.withPackages (ps: [ ps.tomlkit ]);
  settings = pkgs.linkFarm "agent-defaults" {
    "codex.toml" = ./codex.toml;
    "codex-hooks.json" = ../private_dot_codex/hooks.json;
    "claude.json" = ../private_dot_claude/settings.json;
    "agy-hooks.json" = ../private_dot_gemini/config/hooks.json;
  };
in
{
  home.file = {
    ".codex/AGENTS.md".source = ../private_dot_codex/AGENTS.md;
    ".codex/agents" = { source = ../private_dot_codex/private_agents; recursive = true; };
    ".codex/compact-prompt.md".source = ../private_dot_codex/private_compact-prompt.md;
    ".codex/research.config.toml".source = ../private_dot_codex/research.config.toml;
    ".codex/rules/default.rules".source = ../private_dot_codex/rules/default.rules;
    ".codex/statusline.py".source = ../private_dot_codex/statusline.py;
    ".codex/hooks/pre_tool_use_block_pipe_shell.py".source = ../private_dot_codex/hooks/pre_tool_use_block_pipe_shell.py;
    ".claude/CLAUDE.md".source = ../private_dot_claude/CLAUDE.md;
    ".claude/statusline.sh" = { source = ../private_dot_claude/executable_statusline.sh; executable = true; };
    ".claude/hooks/lint-skill-japanese.sh" = {
      source = ../private_dot_claude/hooks/executable_lint-skill-japanese.sh;
      executable = true;
    };
    ".claude/skills".source = config.lib.file.mkOutOfStoreSymlink shared;
    ".gemini/config/rules/japanese-writing.md".source = ../private_dot_gemini/config/rules/japanese-writing.md;
    ".gemini/antigravity-cli/statusline.sh" = {
      source = ../private_dot_gemini/antigravity-cli/executable_statusline.sh;
      executable = true;
    };
  } // lib.listToAttrs (map (file: lib.nameValuePair ".claude/rules/${file}" {
    source = ../private_dot_claude/rules + "/${file}";
  }) (lib.filter (file: !lib.hasPrefix "remove_" file)
    (lib.attrNames (builtins.readDir ../private_dot_claude/rules))))
  // lib.listToAttrs (map (name: lib.nameValuePair ".agents/skills/${name}" {
    source = skills + "/${name}";
    recursive = true;
  }) names)
  // lib.listToAttrs (map (name: lib.nameValuePair ".gemini/config/skills/${name}" {
    source = config.lib.file.mkOutOfStoreSymlink "${shared}/${name}";
  }) names);

  # All application-owned files stay writable. Only declared defaults enter the store.
  home.activation.agentSettings = lib.hm.dag.entryAfter [ "linkGeneration" ] ''
    run ${python}/bin/python3 -I ${./agent-settings.py} ${settings}
  '';
}
