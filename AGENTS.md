# Dotfiles

Edit managed files in `~/dotfiles`. Keep local credentials and application state outside the repository.

- On the personal Apple Silicon Mac, check the target mappings in `home.nix` and `home/agent-settings.nix`. Apply changes with `home-manager switch --impure --flake ~/dotfiles`.
- On work machines using mise and on Linux, use `chezmoi source-path` to find the source and apply changes with `chezmoi apply --force`.
- Shared files retain the chezmoi naming conventions. For example, `private_dot_claude/CLAUDE.md` supplies `~/.claude/CLAUDE.md`.
