usage() {
  cat <<'HELP'
Usage: dots COMMAND
  apply          Build and activate ~/dotfiles
  update         Update shared CLI packages, keeping Neovim pinned
  update nvim    Update only the Neovim input
  search TERM    Search the shared nixpkgs revision
  generations    List Home Manager generations
  rollback       Activate the previous generation without editing ~/dotfiles
HELP
}

invalid() {
  usage >&2
  exit 2
}

root="$HOME/dotfiles"
case ${1:-help} in
  help|-h|--help) usage; exit 0 ;;
  generations)
    [[ $# == 1 ]] || invalid
    exec home-manager generations
    ;;
  search)
    [[ $# == 2 && -n $2 && $2 != -* ]] || invalid
    exec nix search --quiet --quiet --inputs-from "$root" nixpkgs "$2"
    ;;
  apply|rollback) [[ $# == 1 ]] || invalid ;;
  update)
    if [[ $# == 1 ]]; then
      input=nixpkgs
    elif [[ $# == 2 && $2 == nvim ]]; then
      input=neovimPkgs
    else
      invalid
    fi
    ;;
  *) invalid ;;
esac

# Coding agent updates also activate the entire Home Manager configuration.
exec 9>"$HOME/.local/state/home-manager/agent-update.lock"
flock 9
case $1 in
  apply) exec home-manager switch --impure --flake "$root" ;;
  rollback) exec home-manager switch --rollback ;;
esac

cd "$root" || exit 1
candidate=$(mktemp "$root/.flake.lock.XXXXXXXX")
trap 'rm -f "$candidate"' EXIT
cp -p flake.lock "$candidate"
nix flake update "$input" --output-lock-file "$candidate"
if cmp -s flake.lock "$candidate"; then
  echo "$input is already up to date."
  exit 0
fi

# Keep the working lock file intact until the new generation is active.
generation=$(nix build --impure --no-link --print-out-paths --no-update-lock-file \
  --reference-lock-file "$candidate" ".#homeConfigurations.$USER.activationPackage")
"$generation/activate"
mv "$candidate" flake.lock
echo "Updated $input in $root/flake.lock"
if [[ $input == neovimPkgs ]]; then
  "$generation/home-path/bin/nvim" --version | sed -n '1p'
fi
