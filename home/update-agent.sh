#!/bin/bash
set -euo pipefail

agent=$1
root="$HOME/dotfiles"
pins="$root/home/agents.json"
get() { curl -fsSL --proto '=https' --retry 2 "$1"; }

case "$agent" in
  codex)
    release=$(get https://api.github.com/repos/openai/codex/releases/latest | jq -e '
      (.tag_name | ltrimstr("rust-v")) as $version |
      .assets[] | select(.name == "codex-package-aarch64-apple-darwin.tar.gz") |
      {version: $version, url: .browser_download_url, sha256: (.digest | ltrimstr("sha256:"))}')
    ;;
  claude)
    base=https://downloads.claude.ai/claude-code-releases
    version=$(get "$base/latest")
    [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
    release=$(get "$base/$version/manifest.zst.json" | jq -e --arg base "$base" --arg v "$version" '
      select(.version == $v) | .platforms["darwin-arm64"] |
      {version: $v, url: "\($base)/\($v)/darwin-arm64/\(.binary)", sha256: .checksum}')
    ;;
  agy)
    release=$(get https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests/darwin_arm64.json |
      jq -e '{version, url, sha512}')
    ;;
  *) exit 2 ;;
esac

version=$(jq -er '
  select(.url | startswith("https://")) |
  select((.sha256 // "" | test("^[a-f0-9]{64}$")) or (.sha512 // "" | test("^[a-f0-9]{128}$"))) |
  .version | select(test("^[0-9]+[.][0-9]+[.][0-9]+$"))' <<<"$release")
old=$(jq -er --arg name "$agent" '.[$name].version' "$pins")
if [[ $version == "$old" ]]; then
  jq -e --arg name "$agent" --argjson new "$release" '.[$name] == $new' "$pins" >/dev/null ||
    { echo "$agent $version: release metadata changed, keeping existing pin" >&2; exit 1; }
  echo "$agent $version is already pinned."
  exit 0
fi

# Build exactly the Git-visible working tree with just the selected pin changed.
tmp=$(mktemp -d "${TMPDIR:-/tmp}/agent-update.XXXXXXXX")
trap 'rm -r "$tmp"' EXIT
cd "$root"
git ls-files -z | tar -cf - --null -T - | tar -xf - -C "$tmp"
jq --arg name "$agent" --argjson new "$release" '.[$name] = $new' "$pins" > "$tmp/home/agents.json"
generation=$(nix build --impure --no-link --print-out-paths --no-update-lock-file \
  "$tmp#homeConfigurations.$USER.activationPackage")
"$generation/activate"
mv "$tmp/home/agents.json" "$pins"
echo "$agent $old -> $version"
