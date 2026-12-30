{ config, lib, pkgs, ... }:

let
  dots = pkgs.writeShellApplication {
    name = "dots";
    runtimeInputs = [ pkgs.flock ];
    text = builtins.readFile ./home/dots.sh;
  };
  ctxguard = pkgs.buildGoModule {
    pname = "ctxguard";
    version = "unstable";
    src = ./tools/ctxguard;
    vendorHash = null;
    nativeCheckInputs = [ pkgs.git pkgs.python3 ];
  };
  configDir = ./private_dot_config;
  code = ./private_Library + "/private_Application Support/private_Code/User";
  shell = file: builtins.readFile (./home + "/${file}");
in
{
  imports = [ ./home/agents.nix ./home/agent-settings.nix ];
  home.stateVersion = "26.11";
  programs.home-manager.enable = true;
  targets.darwin.copyApps.enable = false;

  home.packages = [ pkgs.mise pkgs.sheldon pkgs.herdr ctxguard dots ];
  programs.direnv = {
    enable = true;
    enableZshIntegration = false; # The shared zshrc already installs the hook.
    nix-direnv.enable = true;
  };

  home.file = {
    ".zprofile".text = shell "zprofile" + shell "nix-daemon.sh";
    ".zshenv".source = ./dot_zshenv;
    ".zshrc".text = shell "zshrc-base" + ''
      if [[ -t 0 ]]; then
        source ${config.home.profileDirectory}/share/fzf/key-bindings.zsh
        source ${config.home.profileDirectory}/share/fzf/completion.zsh
      fi
    '' + shell "zshrc";
    ".gitconfig".source = ./dot_gitconfig;
    ".npmrc".source = ./dot_npmrc;
    ".tmux.conf".source = ./dot_tmux.conf;
    ".textlintrc".source = ./dot_textlintrc;
    ".vimrc".source = ./dot_vimrc;
    "AGENTS.md".source = ./AGENTS.md;
    "CLAUDE.md".source = ./CLAUDE.md;
    # Existing mise shims and external callers use these absolute paths.
    ".local/bin/mise".source = "${pkgs.mise}/bin/mise";
    ".local/bin/herdr".source = "${pkgs.herdr}/bin/herdr";
    ".local/bin/sheldon".source = "${pkgs.sheldon}/bin/sheldon";
    ".local/bin/ctxguard".source = "${ctxguard}/bin/ctxguard";
    ".local/bin/acpp" = { source = ./bin/executable_acpp; executable = true; };
    "Library/Application Support/Code/User/settings.json".source = code + "/settings.json";
    "Library/Application Support/Code/User/keybindings.json".source = code + "/keybindings.json";
  };

  xdg.configFile = lib.genAttrs [
    "aerospace" "coc" "ctxguard" "ghostty" "git" "herdr" "hunk" "lazygit" "lsd"
    "nvim/after" "nvim/lua" "nvim/snippets" "rex" "sheldon" "wezterm" "yazi"
  ] (dir: { source = configDir + "/${dir}"; recursive = true; }) // {
    "mise/config.toml".source = ./home/mise.toml;
    "nvim/init.lua".source = configDir + "/nvim/init.lua";
    "zed/settings.json".source = configDir + "/zed/private_settings.json";
    "zed/keymap.json".source = configDir + "/zed/keymap.json";
  };

  # lazy.nvim writes its own lock file after installation.
  home.activation.nvimLock = lib.hm.dag.entryAfter [ "linkGeneration" ] ''
    if [[ ! -e "$HOME/.config/nvim/lazy-lock.json" ]]; then
      run install -m644 ${configDir}/nvim/lazy-lock.json "$HOME/.config/nvim/lazy-lock.json"
    fi
  '';

  home.activation.rexAppearance = lib.hm.dag.entryAfter [ "writeBoundary" ] ''
    run ${pkgs.runtimeShell} ${./home/rex-appearance.sh}
  '';
}
