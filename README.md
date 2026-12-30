<h1 align="center">
  <img src="assets/icon.jpg" width="100" alt="icon" /><br>
  dotfiles
</h1>

このリポジトリでは Nix を標準とし、共通の CLI を [flake.nix](flake.nix) で管理する。Apple Silicon 搭載の Mac では、Home Manager で設定ファイルも管理する。
Node.js や pnpm など、プロジェクトごとにバージョンが変わるツールは各リポジトリの Nix Flake で指定する。
プロジェクトに `mise.toml` がある場合は、[Nix と mise を併用できる](#mise-を併用する)。

[初回セットアップ](#初回セットアップ) · [Home Manager の操作](#home-manager-の操作) · [開発環境の切り替え](#開発環境の切り替え) · [設定ファイルの場所](#設定ファイルの場所) · [個人スキルの使い方](#個人スキルの使い方)

## 初回セットアップ

Git と curl が使える環境で、このリポジトリを `~/dotfiles` に取得する。

```sh
git clone https://github.com/daikichiba9511/dotfiles.git ~/dotfiles
```

### 実行前に確認する設定

- [Git の設定](dot_gitconfig)にはコミットに使う名前とメールアドレスが含まれる。別のアカウントで使う場合は自分の情報に変更する。
- Home Manager が適用する [Codex の初期設定](home/codex.toml)では `approval_policy = "never"` と `sandbox_mode = "danger-full-access"` を指定している。既存の設定にこれらの項目がない場合に追加されるため、利用環境に合うかを確認する。
- 既存の Mac を移行するときは、[Home Manager の配置先](home.nix)と重複するファイルや `~/.local/bin` の既存の CLI を退避する。
- `nix profile list` に旧 `dotfiles` がある場合は、重複を避けるため移行前に `nix profile remove dotfiles` でその項目を外す。

### Nix でセットアップする

[install.sh](install.sh) は引数を省略すると `nix` プロファイルを使う。実行時に `git pull --ff-only` でリポジトリを更新する。

```sh
bash ~/dotfiles/install.sh
```

Mac では [bin/install-nix](bin/install-nix) が必要に応じて Nix をインストールし、現在のユーザーに Home Manager の設定を適用する。
完了後に新しいターミナルを開き、`dots --help` と `dots generations` で確認する。

Linux では共通の CLI を Nix プロファイルで管理し、[設定ファイルを chezmoi で反映する](#chezmoi-で設定を反映する)。

## Home Manager の操作

Mac では Home Manager が [`dots`](home/dots.sh) をインストールする。どのディレクトリから実行しても `~/dotfiles` を使う。Graphviz は従来どおり `dot` で呼び出せる。

| やりたいこと | コマンド | 対象 |
| --- | --- | --- |
| パッケージを探す | `dots search btop` | 共通ツール用に固定した nixpkgs |
| 編集した設定を反映する | `dots apply` | Home Manager の設定一式 |
| 共通 CLI を更新する | `dots update` | `flake.lock` の `nixpkgs` |
| Neovim 本体だけを更新する | `dots update nvim` | `flake.lock` の `neovimPkgs` |
| 過去の構成を確認する | `dots generations` | Home Manager の世代一覧 |
| 一つ前の構成に戻す | `dots rollback` | 現在有効な世代 |

### CLI を追加・削除する

たとえば `btop` を使いたいときは、`dots search btop` でパッケージ名を調べる。使う範囲に合わせて編集先を選ぶ。

| 使う範囲 | 編集先 | 追加する値 |
| --- | --- | --- |
| Mac と Linux で共通 | [flake.nix](flake.nix) の `tools` 内にある `with pkgs; [ … ]` | `btop` |
| Mac のみ | [home.nix](home.nix) の `home.packages` | `pkgs.btop` |
| 特定のプロジェクトのみ | そのリポジトリの `flake.nix` にある開発シェルの `packages` | `pkgs.btop` |

`~/dotfiles` を編集したら `dots apply` でこの Mac に反映する。削除するときは一覧から該当項目を外して再度 `dots apply` を実行する。
新しいファイルを Flake から参照するときは、先にそのファイルを `git add` で Git の管理対象に加える。

### 更新とロールバック

`dots update` を実行しても Neovim 本体のバージョンは変わらない。Neovim のプラグインは lazy.nvim が管理する。
Hunk のビルドに使うパッケージと、Home Manager 側の `home.packages` も共通 CLI とは別に固定している。

更新があるときは、変更後の構成をビルドして適用し、成功後に [flake.lock](flake.lock) を書き換える。
**未コミットの設定変更も一緒に反映される。** 実行前に `git -C ~/dotfiles status --short` で確認できる。

Home Manager は適用した構成を「世代」として保存する。`dots rollback` で前の世代に戻しても、作業中のファイルや `flake.lock` は変わらない。
以前のバージョンを使い続ける場合は、次の `dots apply` の前に設定ファイルと固定バージョンも戻しておく。

<details>
<summary>反映前にビルドを試す場合や、戻した世代に dots がない場合</summary>

ビルドだけを試すときは次のコマンドを使う。

```sh
home-manager build --impure --flake ~/dotfiles --no-out-link
```

現在のファイルを直接反映するには、`dots apply` と同じコマンドを実行する。

```sh
home-manager switch --impure --flake ~/dotfiles
```

`--impure` は、[flake.nix](flake.nix) が実行時に環境変数 `USER` と `HOME` からユーザー名とホームディレクトリを取得するために必要になる。

</details>

### コーディングエージェントを更新する

| CLI | 更新コマンド |
| --- | --- |
| Codex | `codex update` |
| Claude Code | `claude update` |
| Antigravity | `agy update` |

[更新スクリプト](home/update-agent.sh)は、指定した CLI の最新の公式リリースを調べる。Nix が配布元のチェックサムと照合し、Home Manager が構成全体を適用する。
このとき、ほかの未コミットの設定変更も反映される。
成功すると [home/agents.json](home/agents.json) の該当する CLI の項目だけが更新され、次回の起動から新しいバージョンを使える。

以前のバージョンに戻すには、該当する項目を元の内容に戻して `dots apply` を実行する。
ほかの Mac でも同じバージョンを使う場合は、更新した `home/agents.json` をコミットして共有する。

## 開発環境の切り替え

### Nix Flake を使う

Mac では Home Manager が direnv と nix-direnv をインストールし、[zsh の設定](home/zshrc)でディレクトリ移動時の処理を登録する。

- 一時的に使う場合は、プロジェクトのルートで `nix develop` を実行する。
- 自動で切り替える場合は、`.envrc` に `use flake` があることと、ほかに実行される処理を確認してから `direnv allow` を実行する。以後はディレクトリに入ると開発環境が有効になり、外に出ると元の環境に戻る。

**pnpm が見つからないとき**は、まずプロジェクトの `flake.nix` に pnpm が含まれているかを確認する。
そのディレクトリで `nix develop --command pnpm --version` が成功し、通常のシェルでは見つからない場合は、`direnv status` で `.envrc` の読み込み状況を確認する。
`.envrc` を変更したときは、内容を確認して再度 `direnv allow` を実行する。

### mise を併用する

Mac では [Home Manager](home.nix) が mise もインストールする。プロジェクトの `mise.toml` を確認し、そのディレクトリで `mise exec -- <コマンド>` を実行する。

たとえば、プロジェクトが指定した Bun のバージョンを確認するには次のコマンドを使う。

```sh
mise exec -- bun --version
```

mise の設定はこのコマンドの実行中だけ有効になる。普段のシェルで使う Bun は変わらない。

併用するだけなら `install.sh` の `--profile mise` は不要。このオプションは、共通の CLI も [mise](private_dot_config/mise/config.toml.tmpl) で管理し、設定ファイルを chezmoi で配置するときに使う。

## エディタとターミナル

| ツール | 設定 |
| --- | --- |
| [Neovim](private_dot_config/nvim/) | lazy.nvim でプラグインを管理。補完は blink.cmp、言語サーバーの設定は nvim-lspconfig と Mason、構文解析は nvim-treesitter、ファイルやコードの検索には snacks.nvim を使う。 |
| [Ghostty](private_dot_config/ghostty/config) | メインのターミナル。タブ操作と画面分割のキーを WezTerm とそろえている。 |
| [Rex](private_dot_config/rex/init.lua) | `Cmd+K` で画面を消去し、`Cmd+Shift+K` で新しいタブを開く。`Ctrl+B` に続けて `w` を押すとセッションを選べる。 |
| [Herdr](private_dot_config/herdr/config.toml) | コーディングエージェントを複数のペインで使う。 |
| [zsh](home/zshrc) | プロンプトに現在のディレクトリと Git ブランチを表示する。 |

Neovim、Ghostty、Herdr のテーマは Rose Pine Dawn にそろえている。

### キーバインド

<details>
<summary>Ghostty</summary>

| キー | 操作 |
| --- | --- |
| `Cmd+T` または `Cmd+Shift+K` | 新しいタブを開く |
| `Cmd+Shift+J` | タブを閉じる |
| `Cmd+Shift+H/L` | 前後のタブに移動する |
| `Cmd+Shift+Backslash` | 右に分割する |
| `Cmd+Shift+-` | 下に分割する |
| `Cmd+Shift+W` | 現在のペインを閉じる |
| `Ctrl+Shift+H/J/K/L` | ペイン間を移動する |
| `Ctrl+Alt+Shift+H/J/K/L` | ペインの大きさを変える |

</details>

<details>
<summary>Herdr</summary>

`Ctrl+B` を押してから次のキーを押す。

| キー | 操作 |
| --- | --- |
| `v` | 右に分割する |
| `-` | 下に分割する |
| `h/j/k/l` | ペイン間を移動する |
| `c` | 新しいタブを開く |
| `n/p` | 前後のタブに移動する |
| `w` | ワークスペースを切り替える |
| `g` | セッションナビゲーターを開く |
| `q` | セッションから切り離す |

Herdr 内で [`ccs`](bin/ccs) を実行すると、右側のペインに Claude Code が起動する。

</details>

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
| [spec-behavior](private_dot_agents/skills/spec-behavior/SKILL.md) | 表と Mermaid でシステムの振る舞いを記述し、仕様と実装を照合する。 |
| [topic-learning-slides](private_dot_agents/skills/topic-learning-slides/SKILL.md) | 調べた技術や解法を、出典と図解を含む日本語の学習用スライドにまとめる。 |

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

## ctxguard でセッションを引き継ぐ

Codex CLI、Claude Code、Antigravity は [ctxguard](tools/ctxguard/) のフックを使う。
Home Manager は ctxguard をビルドして `~/.local/bin/ctxguard` に配置する。chezmoi を使う場合は `chezmoi apply` の際にビルドする。

[設定ファイル](private_dot_config/ctxguard/config.json)は `~/.config/ctxguard/config.json` に配置される。
セッションの状態と引き継ぎ用の記録は `~/.local/state/ctxguard/` に保存する。

### 警告と上限

既定の設定（`"enforcement": "warn"`）では、上限に達すると `HANDOFF_READY` に移り、引き継ぎ用の記録を自動保存する。モデルとステータスラインに通知し、作業は継続できる。
各段階の条件は、いずれか一つを満たすと適用される。強制停止は `"lock"` の場合に限る。

| 段階 | コンテキスト使用率 | トークン数 | 稼働時間 | ツール呼び出し |
| --- | --- | --- | --- | --- |
| 警告（`WARNED`） | 60% | 240,000 | 150 分 | 300 回 |
| 上限 | 75% | 320,000 | 210 分 | 400 回 |
| 強制停止の条件 | 85% | 380,000 | `DRAINING` 開始後にさらに 15 分 | `DRAINING` 開始後にさらに 30 回 |

`max_compactions` の既定値は 2 回。使用率とトークン数は 2 回目の圧縮後から判定し、稼働時間とツール呼び出し回数は最初から判定する。
稼働時間はイベント間隔を最大 5 分として加算する。

`enforcement` を `"lock"` に変えると、上限に達したセッションは `DRAINING` に移り、`Stop` で `LOCKED` になる。
表の強制停止条件に達した場合や 3 回目の圧縮が発生した場合は、すぐに `LOCKED` になる。復帰には `/compact` または `ctxguard unlock` を使える。

### 引き継ぎと履歴の扱い

上限に達した後の `Stop` や `ctxguard handoff` の実行時に、元の依頼、リポジトリの状態、参照ファイル、検証結果の鮮度、関連する `pueue` ジョブを記録する。
引き継ぎにモデルの提案は含めない。同じリポジトリとブランチで 30 分以内に `/clear` または新規セッションを開始すると、`SessionStart` で未使用の記録を一度だけ読み込む。

通常のセッションでは過去の会話ログの読み取りを制限する。利用者が `/reflect`、`/automate-me` または `ctxguard allow-history` を明示的に実行した場合は、既定で 20 分間だけ読み取りを許可する。

`ctxguard check` は元の要件、成果物の差分、先に実行したテストの結果を別の提供元のモデルに渡し、不整合を調べる。
`.git` やメモは対象から外し、監査モデルにはツールを使わせない。

| コマンド | 用途 |
| --- | --- |
| `ctxguard status [--all]` | セッションの状態・使用率・アクティブ時間を確認 |
| `ctxguard rereads [--json]` | 現在の作業ツリーで、別セッションと読み取り範囲が重なった回数とバイト数を確認 |
| `ctxguard extend` | 稼働時間を 30 分、ツール呼び出しの上限を 60 回、1 回だけ延長する。トークン数と圧縮回数の上限は変わらない |
| `ctxguard unlock [--session <ref>]` | 対象セッションのロックを解除し、警告のみの運用に切り替える |
| `ctxguard handoff [--lock]` | 引き継ぎ用の記録をすぐに保存する |
| `ctxguard check [--test-cmd "..."] [--dry-run]` | 成果物を別のモデルで検証する |
| `ctxguard resume [--raw-json]` | 最新の引き継ぎ記録を表示する |
| `ctxguard job <job_id> <artifact_path> [--status running]` | 任意の外部ジョブを手動登録・更新（`pueue` ジョブはハンドオフ時に自動収録） |
| `ctxguard allow-history [--ttl-minutes 20]` | 過去の会話ログの読み取りを一時的に許可する |

端末では `ctxguard --help` で目的から操作を選び、`ctxguard help rereads` や `ctxguard check --help` で詳しい使い方を確認できる。ヘルプの表示だけでは保存や監査は始まらない。

使い分けを相談するには、Codex で `$ctxguard`、Claude Code と agy で `/ctxguard` を使う。たとえば「`$ctxguard` この作業ツリーで再読の多いファイルを調べ、次回の調査で再利用できる根拠を教えて」と依頼できる。

操作が決まっていれば `ctxguard-status`、`ctxguard-handoff`、`ctxguard-resume`、`ctxguard-check` を同じ接頭辞で直接呼び出せる。`extend`、`unlock`、`allow-history` は人間が別の端末で実行する。

Codex CLI のフックを追加・更新した後は、`/hooks` で内容を確認し、信頼するフックを承認する。

Codex CLI では実験機能 `tui_extensions_statusline` を使い、[ステータスライン](private_dot_codex/statusline.py) に表示中のスレッドの状態を加える。`[12m(c1)]` は稼働時間が12分で、コンテキストを1回圧縮したことを表す。警告時には `[WARN(12m,c1)]` と表示する。稼働時間はフックの実行時に更新される。

設定を反映したら Codex CLI を再起動する。`/statusline` の `Choose a status line provider` で `Codex + ctxguard` と `Default status line` を切り替えられる。

### コードの再読を計測する

Git の作業ツリー内で `ctxguard rereads` を実行すると、計測開始後の合計と、セッション間で重複したバイト数が多い順に最大15ファイルを表示する。`--json` では全件を出力する。作業ツリーごとに集計し、相対パスとファイル全体の SHA-256 が一致する場合だけ読み取り範囲を比較する。

たとえば、セッション A が1〜100行目を読み、セッション B が51〜150行目を読むと、再読は1回で、重複は51〜100行目の分になる。B が同じ範囲をもう一度読むと、その分はセッション内の重複にだけ加える。表示する割合の分母は、照合できた読み取りの合計バイト数。トークン数や削減可能な費用は推定しない。

Codex と Claude Code の `PostToolUse` で、`Read` や単純な `cat`、`head`、`tail`、`sed -n '開始行,終了行p'` の出力をファイルと照合する。対象はツール呼び出しごとに先頭16件まで、各2 MiB 以下のテキストファイル。`rg` の検索結果や、出力が途中で省略されて照合できない範囲は集計に含めない。

計測用の記録は ctxguard の状態ディレクトリ内の `reads/` に保存する。記録するのは時刻、ハッシュ化したセッションと呼び出しの識別子、相対パス、ファイルのハッシュ、バイト範囲だけ。過去の会話ログからの集計や、読み取った本文の保存は行わない。

## 設定ファイルの場所

Home Manager は静的な設定ファイルをリンクする。変更するときは `~/dotfiles` にある元のファイルを編集して `dots apply` を実行する。

| 変更したいもの | 編集するファイル |
| --- | --- |
| 共通 CLI とバージョンの固定先 | [flake.nix](flake.nix)、[flake.lock](flake.lock) |
| Mac 固有の CLI と設定ファイルの配置 | [home.nix](home.nix) |
| ログイン時の環境変数と Nix の読み込み | [home/zprofile](home/zprofile)、[home/nix-daemon.sh](home/nix-daemon.sh) |
| zsh の履歴、補完、エイリアス、プロンプト | [home/zshrc-base](home/zshrc-base)、[home/zshrc](home/zshrc) |
| Neovim、Ghostty、Rex などの設定 | [private_dot_config/](private_dot_config/) |
| VS Code の設定とキー割り当て | [User/](private_Library/private_Application%20Support/private_Code/User/) |
| コーディングエージェントの配布物と起動方法 | [home/agents.json](home/agents.json)、[home/agents.nix](home/agents.nix) |
| 共通スキルとエージェントごとの配置 | [private_dot_agents/skills/](private_dot_agents/skills/)、[home/agent-settings.nix](home/agent-settings.nix) |
| mise の共通設定 | [home/mise.toml](home/mise.toml) |
| chezmoi の除外設定と zsh のテンプレート | [.chezmoiignore](.chezmoiignore)、[dot_zshrc.tmpl](dot_zshrc.tmpl)、[dot_zprofile.tmpl](dot_zprofile.tmpl) |

### chezmoi で設定を反映する

`chezmoi source-path ~/.zshrc` のように配置先から編集元を調べ、`~/dotfiles` 内で編集する。
`chezmoi diff` で変更を確認してから `chezmoi apply` で反映する。ローカルの変更を上書きしてよい場合は `chezmoi apply --force` を使える。

Linux の Nix 構成では [適用スクリプト](run_onchange_before_15-apply-nix-profile.sh.tmpl) が `flake.nix` または `flake.lock` の変更を検出し、Nix プロファイルを更新する。

### ローカルに残す情報

Codex、Claude Code、Antigravity が書き換える設定は、[反映スクリプト](home/agent-settings.py)が既存の値を保ちながら不足する項目やフックを追加する。
認証情報やアプリの実行状態はリポジトリにコピーしない。`private_` は chezmoi のファイル名規則であり、GitHub での公開範囲は変わらない。

実験記録（`experiments/`）、生成した資料（`artifacts/`）、作業メモ（`tasks/`）は [.gitignore](.gitignore) と [.chezmoiignore](.chezmoiignore) で管理対象から外している。
公開前に `git diff --cached` で送信する内容を確認する。

## 参考資料

- [chezmoi](https://www.chezmoi.io/)
- [yutkat/dotfiles](https://github.com/yutkat/dotfiles)
- [FelixKratz/dotfiles](https://github.com/FelixKratz/dotfiles)
- [nikitabobko/AeroSpace](https://github.com/nikitabobko/AeroSpace)
