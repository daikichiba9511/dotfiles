{
  description = "Personal macOS home and shared CLI packages";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    neovimPkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    home-manager.url = "github:nix-community/home-manager/release-26.11";
    flake-utils.url = "github:numtide/flake-utils";
    hunk = {
      url = "github:modem-dev/hunk";
      # Keep the working Hunk build. Newer Clang rejects Zig 0.15.2 on this Mac.
      inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    };
  };

  outputs =
    {
      self,
      nixpkgs,
      neovimPkgs,
      flake-utils,
      home-manager,
      hunk,
    }:
    let
      username = builtins.getEnv "USER";
    in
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
          neovimPkgs.legacyPackages.${system}.neovim-unwrapped
          ghq
          typst
          go
          bun
          # markdown LSP/lint CLIs (consumed by nvim efm-langserver / nvim-lint)
          markdownlint-cli2
          textlint
        ])
        # On macOS Home Manager installs direnv and its nix-direnv integration.
        ++ pkgs.lib.optional pkgs.stdenv.hostPlatform.isLinux pkgs.direnv;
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
    )
    // {
      # Only the personal Home Manager configuration needs the local account.
      homeConfigurations = nixpkgs.lib.optionalAttrs (username != "") {
        ${username} = home-manager.lib.homeManagerConfiguration {
          pkgs = home-manager.inputs.nixpkgs.legacyPackages.aarch64-darwin;
          modules = [
            ./home.nix
            {
              home.username = username;
              home.homeDirectory = builtins.getEnv "HOME";
              home.packages = [ self.packages.aarch64-darwin.default ];
            }
          ];
        };
      };
    };
}
