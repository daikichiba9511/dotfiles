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
| [nnc-mode](private_dot_agents/skills/nnc-mode/SKILL.md) | ML 実験、API・バックエンド開発（機能追加・不具合修正・高速化）、インフラ変更、データ移動、調査、レビュー。スキルを改訂するときは失敗例から新旧の振る舞いを比べる。 |
| [japanese-tech-revise](private_dot_agents/skills/japanese-tech-revise/SKILL.md) | 既存の日本語技術文書・設計メモ・記事原稿の表記修正、推敲、構成の組み直し、レビュー。 |
| [japanese-tech-generation](private_dot_agents/skills/japanese-tech-generation/SKILL.md) | メモや資料から、読み手に合わせて日本語の技術記事・設計文書・まとまった解説を新しく書く。 |
| [explain-agent-work](private_dot_agents/skills/explain-agent-work/SKILL.md) | 直前の差分や実行結果を、図・具体例・理解を確かめる問題のある HTML 教材にする。 |

コーディング規則は[共通の設計原則](private_dot_agents/skills/nnc-mode/principles/engineering.md)と、[Python](private_dot_agents/skills/nnc-mode/languages/python.md)・[TypeScript](private_dot_agents/skills/nnc-mode/languages/typescript.md) 固有の書き方に分かれる。実験とプロダクトで同じ文書を使い、扱う言語の分だけ読む。

日本語の原稿を新しく書く場合も既存原稿を直す場合も、本文を読み直してから同梱の Bun スクリプトで点検する。推敲では編集前後を比べ、数値や否定、推量の強さが変わった箇所を原文に戻って確かめる。レビューだけを頼んだ場合は、原稿を編集せず、指摘と修正案を返す。

agy の非対話レビューは `agy -p '/nnc-mode この差分をレビューして'` と呼べる。読み取り許可が必要な環境では、スキルと参照先の実パスに対する `read_file` を起動時の `--settings` で指定する。[Antigravity CLI permissions](https://antigravity.google/docs/permissions?tab=cli)

スキルを改訂するときは、[失敗例を使った比較手順](private_dot_agents/skills/nnc-mode/playbooks/revise.md)に沿って、同じ依頼で改訂前後の判断を確かめる。

### 明示起動で使う専門スキル（pstack 由来）

いずれも明示起動専用（`disable-model-invocation: true` / Codex `allow_implicit_invocation: false`）。Codex では `$<name>`、Claude Code と agy では `/<name>` で直接呼べる（Antigravity 組み込み `/swarm` との衝突を避けるため、並列スライス実行は `fanout` にしている）。

| Skill | 主な用途 |
| --- | --- |
| [blast-radius](private_dot_agents/skills/blast-radius/SKILL.md) | 差分外の波及破壊（呼び出し元・永続データ・設定・CI）を洗い出し、安全性が依存する1事実をコード実行で実証する。 |
| [interrogate](private_dot_agents/skills/interrogate/SKILL.md) | 独立した複数サブエージェントで変更や設計を敵対的に攻撃し、再現実行で証明された指摘だけを残す。 |
| [arena](private_dot_agents/skills/arena/SKILL.md) | 隔離 worktree で複数アプローチを競作し、ルーブリック採点と手作業の接ぎ木で最良の成果物を作る。 |
| [fanout](private_dot_agents/skills/fanout/SKILL.md) | 独立スライスへの分割並列実行（またはレース実行）を行い、統合レポート・統合検証に集約する。 |
| [sharpen](private_dot_agents/skills/sharpen/SKILL.md) | 着手前に依頼を自分の言葉で言い直し、スコープを広げずに深いプロンプトへ練り直す。 |

### 自己改善を頼むとき

3つとも名前を指定して呼べる。Codex では `$reflect`、Claude Code と agy では `/reflect` と書く。`automate-me` と `correct` も同じ形式で使える。

| こんなとき | 頼み方と成果 |
| --- | --- |
| 複数の仕事で同じ好みを伝えている | [automate-me](private_dot_agents/skills/automate-me/SKILL.md) に「最近の実験と API 開発の依頼から、私が検証をどこで切り上げるかを nnc-mode に反映して」と頼む。案件によって判断が分かれる条件を、既存モードの該当箇所に戻す。 |
| 一つの会話で何度か軌道修正した | [reflect](private_dot_agents/skills/reflect/SKILL.md) に「この会話を振り返って」と頼む。次の仕事でも使える判断と、どのスキルのどこを直すかが返る。提案を選んで反映を頼める。 |
| 同じリポジトリで同種の失敗が繰り返された | [correct](private_dot_agents/skills/correct/SKILL.md) に「列を足すたびに出力側の更新が漏れる。再発を防いで」と頼む。過去の差分から共通の原因を特定し、構造や型、検査で防げるかを実際に確かめる。 |

## セッション寿命管理・非汚染引き継ぎ（`ctxguard`）

Codex CLI・Claude Code・Antigravity (`agy`) すべてに共通フックを接続し、長期セッションによる劣化（Context Rot）と過去履歴検索によるノイズ混入を防ぐ。本体は Go 単一バイナリ（[`tools/ctxguard/`](tools/ctxguard/)）として `chezmoi apply` 時に `~/.local/bin/ctxguard` へ自動ビルドされ、設定は [`~/.config/ctxguard/config.json`](private_dot_config/ctxguard/config.json)、状態と引き継ぎはリポジトリ外の `~/.local/state/ctxguard/` に保存される。

- **運用モードとデフォルト上限（OR 条件・Compaction 2回まで許容）**:
  - 運用モード: デフォルトは `enforcement: "warn"`（上限到達時に機械ハンドオフを自動保存・ターン終了時に最新化し、モデルと statusline に通知するが強制遮断はしない）。強制ロックを有効化したい場合は `config.json` を `"enforcement": "lock"` へ切替可能（`lock` モードでも `/compact` による自動復帰と `ctxguard unlock` をサポート）。
  - Compaction 許容: `max_compactions: 2`（2回までは通過・通知、`ctx_pct` ゲートは最終周のみ有効で 1〜2周目はハーネスの自動 Compaction まで走らせる）
  - 警告 (`WARNED`): `最終周 60% / 240k tok / アクティブ150分 / 300 tool calls`
  - 上限到達 (`HANDOFF_READY` / `lock` モード時は `DRAINING` → `Stop` で `LOCKED`): `最終周 75% / 320k tok / アクティブ210分 / 400 tool calls`
  - 非常上限（`lock` モード時は即 `LOCKED`）: `最終周 85% / 380k tok / Compaction 超過 (3回目) / DRAINING 開始後さらに +30 tool calls または +15分`（イベント間隔は5分キャップのため夜間放置では進まない）
- **完全機械引き継ぎ＋`/clear` 時の自動 `resume`**: 上限到達後の制御返却時（`Stop`）や `ctxguard handoff` で、旧モデルへ1文字も書かせずユーザーの元要件原文・リポジトリ状態・参照ファイル・鮮度 (`stale`) 判定付き検証コマンド記録・対象リポジトリ配下の `pueue` ジョブを機械生成する（次アクション提案は一切引き継がない）。さらに、同一リポジトリ・ブランチで 30 分以内に `/clear` や新規セッションを開始すると `SessionStart` フックが未消費の引き継ぎ事実シートを 1 回だけ自動注入する（`auto_resume_on_session_start`）。
- **過去ログ遮断**: 通常セッションでは過去トランスクリプト読取を遮断し、人間が明示起動した `/reflect`・`/automate-me`（または `ctxguard allow-history`）のみ20分間許可する。
- **成果物限定チェック**: `ctxguard check` で `.git` やメモを除外した純粋な成果物差分・生要件・先行テスト結果だけをツールなしの異ベンダー監査モデルへ渡し、忖度・修正提案なしで不整合事実だけを検証する。

| コマンド | 用途 |
| --- | --- |
| `ctxguard status [--all]` | セッションの状態・使用率・アクティブ時間を確認 |
| `ctxguard rereads [--json]` | 現在の作業ツリーで、別セッションと読み取り範囲が重なった回数とバイト数を確認 |
| `ctxguard extend` | 人間専用の1回限り時間延長（`+30分` / `+60 tools`、トークン上限と Compaction 停止は不変・全条件の残量を表示） |
| `ctxguard unlock [--session <ref>]` | 人間専用の緊急ロック解除（対象セッションの寿命強制ロックを解除しソフト運用へ切替） |
| `ctxguard handoff [--lock]` | 機械生成ハンドオフを即時保存 |
| `ctxguard check [--test-cmd "..."] [--dry-run]` | 成果物限定の第三者チェックを実行 |
| `ctxguard resume [--raw-json]` | 最新のクリーン引き継ぎ事実シートを新セッション向けに表示 |
| `ctxguard job <job_id> <artifact_path> [--status running]` | 任意の外部ジョブを手動登録・更新（`pueue` ジョブはハンドオフ時に自動収録） |
| `ctxguard allow-history [--ttl-minutes 20]` | 人間専用の一時的な過去履歴読取許可 |

端末では `ctxguard --help` で目的から操作を選び、`ctxguard help rereads` や `ctxguard check --help` で詳しい使い方を確認できる。ヘルプの表示だけでは保存や監査は始まらない。

使い分けを相談するには、Codex で `$ctxguard`、Claude Code と agy で `/ctxguard` を使う。たとえば「`$ctxguard` この作業ツリーで再読の多いファイルを調べ、次回の調査で再利用できる根拠を教えて」と依頼できる。

操作が決まっていれば `ctxguard-status`、`ctxguard-handoff`、`ctxguard-resume`、`ctxguard-check` を同じ接頭辞で直接呼び出せる。`extend`、`unlock`、`allow-history` は人間が別の端末で実行する。

※ Codex CLI で初めてフックを有効化／更新した後は、Codex 内で `/hooks` を実行して Trust を付与する。

Codex CLI では実験機能 `tui_extensions_statusline` を使い、[ステータスライン](private_dot_codex/statusline.py) に表示中のスレッドの状態を加える。`[12m(c1)]` は稼働時間が12分で、コンテキストを1回圧縮したことを表す。警告時には `[WARN(12m,c1)]` と表示する。稼働時間はフックの実行時に更新される。

設定を反映したら Codex CLI を再起動する。`/statusline` の `Choose a status line provider` で `Codex + ctxguard` と `Default status line` を切り替えられる。

### コードの再読を計測する

Git の作業ツリー内で `ctxguard rereads` を実行すると、計測開始後の合計と、セッション間で重複したバイト数が多い順に最大15ファイルを表示する。`--json` では全件を出力する。作業ツリーごとに集計し、相対パスとファイル全体の SHA-256 が一致する場合だけ読み取り範囲を比較する。

たとえば、セッション A が1〜100行目を読み、セッション B が51〜150行目を読むと、再読は1回で、重複は51〜100行目の分になる。B が同じ範囲をもう一度読むと、その分はセッション内の重複にだけ加える。表示する割合の分母は、照合できた読み取りの合計バイト数。トークン数や削減可能な費用は推定しない。

Codex と Claude Code の `PostToolUse` で、`Read` や単純な `cat`、`head`、`tail`、`sed -n '開始行,終了行p'` の出力をファイルと照合する。対象はツール呼び出しごとに先頭16件まで、各2 MiB 以下のテキストファイル。`rg` の検索結果や、出力が途中で省略されて照合できない範囲は集計に含めない。

計測用の記録は ctxguard の状態ディレクトリ内の `reads/` に保存する。記録するのは時刻、ハッシュ化したセッションと呼び出しの識別子、相対パス、ファイルのハッシュ、バイト範囲だけ。過去の会話ログからの集計や、読み取った本文の保存は行わない。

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
