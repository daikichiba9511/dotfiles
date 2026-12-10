{
  description = "CLI tools for dotfiles";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    flake-utils.url = "github:numtide/flake-utils";
    hunk = {
      url = "github:modem-dev/hunk";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    {
      self,
      nixpkgs,
      flake-utils,
      hunk,
    }:
    # Current nixpkgs no longer supports Intel macOS.
    flake-utils.lib.eachSystem [ "aarch64-darwin" "aarch64-linux" "x86_64-linux" ] (
      system:
      let
        pkgs = import nixpkgs {
          inherit system;
          overlays = [
            (final: prev: {
              # Use upstream packages once the channel reaches these versions.
              bun =
                if prev.lib.versionAtLeast prev.bun.version "1.4.4" then
                  prev.bun
                else
                  prev.bun.overrideAttrs {
                    version = "1.4.4";
                    src =
                      let
                        sources = {
                          aarch64-darwin = {
                            archive = "bun-darwin-aarch64.zip";
                            sha256 = "c240d7f0ccb90c263a849fcdb09b7ee62630d921348ed6aafda86b9d577bc510";
                          };
                          aarch64-linux = {
                            archive = "bun-linux-aarch64.zip";
                            sha256 = "baa6bb36f51d6e58561e02bbea825038a9df454f673d6d776e8bbf86f8c7850e";
                          };
                          x86_64-linux = {
                            archive = "bun-linux-x64-baseline.zip";
                            sha256 = "e0446eb55995772eb9894bebae9a6be368d985a8b9271ee124486f9946eedd76";
                          };
                        };
                        source = sources.${system};
                      in
                      prev.fetchurl {
                        url = "https://github.com/oven-sh/bun/releases/download/bun-v1.4.4/${source.archive}";
                        inherit (source) sha256;
                      };
                  };
              # Nixpkgs still packages these CLIs with vulnerable Node.js 24.21.0.
              # Bun 1.4.4 contains the patched Brotli decoder and runs both CLIs.
              markdownlint-cli2 = prev.markdownlint-cli2.overrideAttrs (old: {
                postFixup = (old.postFixup or "") + ''
                  while IFS= read -r launcher; do
                    substituteInPlace "$launcher" \
                      --replace-fail "${prev.nodejs}/bin/node" "${final.bun}/bin/bun"
                  done < <(grep -rlF "${prev.nodejs}/bin/node" "$out")
                '';
              });
              textlint = prev.textlint.overrideAttrs (old: {
                postFixup = (old.postFixup or "") + ''
                  substituteInPlace "$out/bin/textlint" \
                    --replace-fail "${prev.nodejs-slim}/bin/node" "${final.bun}/bin/bun"
                '';
              });
            })
          ];
        };
        caBundle =
          if pkgs.lib.versionAtLeast pkgs.cacert.version "3.131.1" then
            pkgs.cacert
          else
            pkgs.cacert.overrideAttrs {
              version = "3.131.1";
              src = pkgs.fetchurl {
                url = "https://raw.githubusercontent.com/nss-dev/nss/refs/tags/NSS_3_131_1_RTM/lib/ckfw/builtins/certdata.txt";
                hash = "sha256-PsK00kDcEsdH6vRQBh24SvdXxIO72jAvninOtdcL5RA=";
              };
            };
        hunk-pkg = hunk.packages.${system}.default;
        tools = [
          hunk-pkg
          caBundle
        ]
        ++ (with pkgs; [
          zsh
          jq
          tree-sitter
          uv
          ripgrep
          lsd
          fd
          bat
          delta
          fzf
          lazygit
          gh
          direnv
          neovim-unwrapped
          ghq
          typst
          go
          bun
          # markdown LSP/lint CLIs (consumed by nvim efm-langserver / nvim-lint)
          markdownlint-cli2
          textlint
        ]);
      in
      {
        packages.default = pkgs.buildEnv {
          name = "dotfiles-tools";
          paths = tools;
        };

        devShells.default = pkgs.mkShellNoCC {
          packages = tools;
          shellHook = ''
            exec ${pkgs.zsh}/bin/zsh
          '';
        };
      }
    );
}
