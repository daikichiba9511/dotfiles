<h1 align="center">
  <img src="assets/icon.jpg" width="100" alt="icon" /><br>
  dotfiles
</h1>

<p align="center">
  <strong>Personal development environment managed with <a href="https://www.chezmoi.io/">chezmoi</a></strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Neovim-0.10+-57A143?style=flat-square&logo=neovim&logoColor=white" alt="Neovim" />
  <img src="https://img.shields.io/badge/Ghostty-Terminal-8B47B0?style=flat-square" alt="Ghostty" />
  <img src="https://img.shields.io/badge/Herdr-Agent%20Multiplexer-286983?style=flat-square" alt="Herdr" />
  <img src="https://img.shields.io/badge/macOS-Tahoe-000000?style=flat-square&logo=apple&logoColor=white" alt="macOS" />
  <img src="https://img.shields.io/badge/Ubuntu-24.04-E95420?style=flat-square&logo=ubuntu&logoColor=white" alt="Ubuntu" />
</p>

---

## Quick Start

Personal machines use the Nix profile by default:

```sh
curl -fsLS https://raw.githubusercontent.com/daikichiba9511/dotfiles/main/install.sh | bash
```

Work machines use the lighter mise profile explicitly:

```sh
curl -fsLS https://raw.githubusercontent.com/daikichiba9511/dotfiles/main/install.sh | bash -s -- --profile mise
```

The profiles have a strict ownership boundary:

| Profile | Global CLI tools | Project runtimes |
|---------|------------------|------------------|
| `nix` (default) | Nix profile | Nix dev shells; mise remains available for repositories that declare mise config |
| `mise` | mise | Each repository's `mise.toml` or supported version file |

Unsupported profile names fail without applying dotfiles.

On the Nix profile, global CLI tools are declared in `flake.nix`. Chezmoi
reapplies the `dotfiles` Nix profile only when `flake.nix` or `flake.lock`
changes. It does not run `nix flake update` automatically.

Project-specific Nix environments are explicit. Enter a repository containing
a development shell and run:

```sh
nix develop
```

Starting zsh does not automatically activate a project development shell.

<details>
<summary><strong>Manual Installation</strong></summary>

```sh
# Install chezmoi
sh -c "$(curl -fsLS get.chezmoi.io)" -- -b ~/.local/bin

# Clone and apply
git clone https://github.com/daikichiba9511/dotfiles.git ~/dotfiles
~/.local/bin/chezmoi init --source ~/dotfiles --apply
```

</details>

---

## Stack

### Editor

| Tool | Description |
|------|-------------|
| **Neovim** | Main editor with lazy.nvim |
| **blink.cmp** | Completion engine |
| **nvim-lspconfig + mason** | LSP management |
| **nvim-treesitter** | Syntax highlighting |
| **fzf-lua + snacks.nvim** | Fuzzy finder & utilities |

### Terminal & Shell

| Tool | Description |
|------|-------------|
| **Ghostty** | GPU-accelerated terminal (main) |
| **Herdr** | Agent-aware terminal multiplexer |
| **zsh** | Shell |
| **zsh prompt** | Minimal prompt without external processes |
| **mise** | Runtime version manager |

### Theme

| Tool | Theme |
|------|-------|
| **Neovim** | Rose Pine |
| **Ghostty** | Rose Pine Dawn |
| **Herdr** | Rose Pine Dawn |

---

## Keybindings

<details>
<summary><strong>Ghostty</strong></summary>

| Key | Action |
|-----|--------|
| `Cmd+Shift + k` | New tab |
| `Cmd+Shift + j` | Close tab |
| `Cmd+Shift + h/l` | Previous/Next tab |
| `Cmd+Shift + \` | Split right |
| `Cmd+Shift + -` | Split down |
| `Cmd+Shift + w` | Close split |
| `Ctrl+Shift + h/j/k/l` | Move between splits |
| `Ctrl+Alt+Shift + h/j/k/l` | Resize split |

</details>

<details>
<summary><strong>Herdr</strong> (prefix: <code>Ctrl+b</code>)</summary>

| Key | Action |
|-----|--------|
| `prefix + v` | Split right |
| `prefix + -` | Split down |
| `prefix + h/j/k/l` | Navigate panes |
| `prefix + c` | New tab |
| `prefix + n/p` | Next/Previous tab |
| `prefix + w` | Switch workspaces |
| `prefix + g` | Open session navigator |
| `prefix + q` | Detach |
| `ccs` | Open Claude Code in a right Herdr split |

</details>

---

## 個人スキルの使い方

Codex では `$nnc-mode`、Claude Code と agy では `/nnc-mode` が共通の入口になる。依頼には「次に何を決めたいか」を書く。同じ「改善したい」でも、一案を試す段階と利用者に提供する段階では、必要な調査やテストが変わる。

| 頼み方 | どこまで進むか |
| --- | --- |
| 「窓幅だけ変えて、次の学習を回す価値があるか見たい」 | 手元の誤予測から基準と一案を比べ、効いた対象と残った誤りを返す。 |
| 「この見逃しを減らす方針を選びたい」 | 原因の仮説を立て、データ・前処理・表現を中心に方法を調べる。安い比較で候補を絞り、本評価に進む根拠を示す。 |
| 「請求 API に返金を追加したい」 | 既存クライアントの約束を確認し、HTTP の入口で応答と業務上の結果をテストする。 |
| 「ジョブが再配信されると残高が二重に増える」 | 同じメッセージをもう一度処理し、DB に残る結果で修正を確かめる。 |
| 「CDK や Terraform の変更で、このキューを維持できるか見て」 | 対象環境の差分に現れる更新・置換・削除から、既存データへの影響を判断する。 |
| 「推論 API を速くして、提供できるか判断して」 | 利用者が頼る応答と失敗時の振る舞いをテストし、代表負荷での改善と保守のコストから判断する。 |
| 「この差分のレビューをして」 | 指摘が起きる条件と根拠を確かめて返す。スキル自体の改善では、失敗した依頼を新旧の版に渡して結果を比べる。 |

| Skill | 主な用途 |
| --- | --- |
| [nnc-mode](private_dot_agents/skills/nnc-mode/SKILL.md) | ML 実験、API・バックエンド開発、インフラ変更、調査、レビュー、既存原稿の推敲。スキルを改訂するときは失敗例から新旧の振る舞いを比べる。 |
| [japanese-tech-generation](private_dot_agents/skills/japanese-tech-generation/SKILL.md) | メモや資料から、読み手に合わせて日本語の技術記事・設計文書・まとまった解説を新しく書く。 |
| [explain-agent-work](private_dot_agents/skills/explain-agent-work/SKILL.md) | 直前の差分や実行結果を、図・具体例・理解を確かめる問題のある HTML 教材にする。 |

コーディング規則は[共通の設計原則](private_dot_agents/skills/nnc-mode/principles/engineering.md)と、[Python](private_dot_agents/skills/nnc-mode/languages/python.md)・[TypeScript](private_dot_agents/skills/nnc-mode/languages/typescript.md) 固有の書き方に分かれる。実験とプロダクトで同じ文書を使い、扱う言語の分だけ読む。

日本語の原稿を新しく書く場合も既存原稿を直す場合も、本文を読み直してから同梱の Bun スクリプトで点検する。推敲では編集前後を比べ、数値や否定、推量の強さが変わった箇所を原文に戻って確かめる。レビューだけを頼んだ場合は、原稿を編集せず、指摘と修正案を返す。

agy の非対話レビューは `agy -p '/nnc-mode この差分をレビューして'` と呼べる。読み取り許可が必要な環境では、スキルと参照先の実パスに対する `read_file` を起動時の `--settings` で指定する。[Antigravity CLI permissions](https://antigravity.google/docs/permissions?tab=cli)

スキルを改訂するときは、[失敗例を使った比較手順](private_dot_agents/skills/nnc-mode/playbooks/revise.md)に沿って、同じ依頼で改訂前後の判断を確かめる。

### 自己改善を頼むとき

3つとも名前を指定して呼べる。Codex では `$reflect`、Claude Code と agy では `/reflect` と書く。`automate-me` と `correct` も同じ形式で使える。

| こんなとき | 頼み方と成果 |
| --- | --- |
| 複数の仕事で同じ好みを伝えている | [automate-me](private_dot_agents/skills/automate-me/SKILL.md) に「最近の実験と API 開発の依頼から、私が検証をどこで切り上げるかを nnc-mode に反映して」と頼む。案件によって判断が分かれる条件を、既存モードの該当箇所に戻す。 |
| 一つの会話で何度か軌道修正した | [reflect](private_dot_agents/skills/reflect/SKILL.md) に「この会話を振り返って」と頼む。次の仕事でも使える判断と、どのスキルのどこを直すかが返る。提案を選んで反映を頼める。 |
| 同じリポジトリで同種の失敗が繰り返された | [correct](private_dot_agents/skills/correct/SKILL.md) に「列を足すたびに出力側の更新が漏れる。再発を防いで」と頼む。過去の差分から共通の原因を特定し、構造や型、検査で防げるかを実際に確かめる。 |

## Structure

```
~/dotfiles/
├── .chezmoiignore          # OS-specific ignore rules
├── install.sh              # Bootstrap script
├── run_once_*.sh.tmpl      # One-time setup scripts
├── private_dot_config/     # ~/.config/*
├── private_dot_local/      # ~/.local/*
└── dot_*                   # ~/.*
```

---

## References

- [chezmoi](https://www.chezmoi.io/)
- [yutkat/dotfiles](https://github.com/yutkat/dotfiles)
- [FelixKratz/dotfiles](https://github.com/FelixKratz/dotfiles)
- [nikitabobko/AeroSpace](https://github.com/nikitabobko/AeroSpace)
