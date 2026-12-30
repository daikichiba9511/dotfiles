{ lib, pkgs, ... }:

let
  pins = lib.importJSON ./agents.json;

  # Keep each signed distribution intact, including Codex's sibling executables.
  package = name: install:
    let pin = pins.${name};
    in pkgs.runCommandLocal "${name}-${pin.version}" {
      src = pkgs.fetchurl (removeAttrs pin [ "version" ]);
    } ''
      mkdir -p "$out/bin"
      ${install}
      export HOME="$TMPDIR"
      "$out/bin/${name}" --version | grep -F '${pin.version}'
    '';

  codex = package "codex" ''
    tar -xzf "$src" -C "$out"
  '';
  claude = package "claude" ''
    ${lib.getExe pkgs.zstd} -dq "$src" -o "$out/bin/claude"
    chmod +x "$out/bin/claude"
  '';
  agy = package "agy" ''
    tar -xzf "$src" antigravity
    install -m755 antigravity "$out/bin/agy"
  '';

  launcher = name: command: pkgs.writeShellScriptBin name ''
    if [[ ''${1-} == update || ( ${name} == claude && ''${1-} == upgrade ) ]]; then
      if (( $# != 1 )); then
        echo "Usage: ${name} update (update the Home Manager pin)" >&2
        [[ $# == 2 && ( $2 == --help || $2 == -h ) ]] && exit 0
        exit 2
      fi
      exec ${lib.getExe pkgs.flock} "$HOME/.local/state/home-manager/agent-update.lock" \
        ${pkgs.runtimeShell} ${./update-agent.sh} ${name}
    fi
    exec ${command} "$@"
  '';

  agents = {
    codex = launcher "codex" "${codex}/bin/codex -c check_for_update_on_startup=false";
    claude = launcher "claude" "env DISABLE_UPDATES=1 ${claude}/bin/claude";
    agy = launcher "agy" "env AGY_CLI_DISABLE_AUTO_UPDATE=1 ${agy}/bin/agy";
  };
in
{
  home.packages = builtins.attrValues agents;

  # Preserve the native installers' paths for callers outside login shells.
  home.file = lib.mapAttrs' (name: pkg:
    lib.nameValuePair ".local/bin/${name}" { source = "${pkg}/bin/${name}"; }
  ) agents // {
    ".local/bin/codex-code-mode-host".source = "${codex}/bin/codex-code-mode-host";
  };
}
