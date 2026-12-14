package main

import (
	"fmt"
	"io"
)

type commandHelp struct {
	name, args, purpose, detail string
}

const sessionHelp = `--session には status の先頭列（例 codex:abc123）を指定できます。
省略時は現在のディレクトリで最後に更新されたセッションを選びます。
該当がなければ全体の最新を選ぶため、並行作業中は対象を明示してください。`

var helpTopics = []commandHelp{
	{"status", "[--all]", "警告が出たら、使用量と引き継ぎの状態を確認する",
		`現在のディレクトリと一致する記録を更新順に最大15件表示します。
--all ではディレクトリの条件を外します。終了済みの記録も含みます。
ctx はコンテキスト使用率とトークン数、cmp は圧縮回数と設定上限、
active は稼働時間、tools はツール実行回数です。料金や累計消費量は示しません。

WARNED は警告、HANDOFF_READY は引き継ぎの準備ができた状態です。
DRAINING なら作業を区切り、LOCKED なら新しいセッションで resume を使います。`},
	{"rereads", "[--json]", "同じコードの再読が多いファイルと重複量を調べる",
		`現在の Git 作業ツリーで計測を始めてからの累計です。
相対パスとファイル全体の SHA-256 が一致する読み取りを比較します。

  READS       出力を照合できた読み取り範囲の数
  REREADS     別セッションで既読の部分を、このセッションで初めて読んだ回数
  CROSS (B)   重複部分のバイト数。同じセッションでの再読分は別集計
  TOTAL (B)   照合できた全範囲の延べバイト数。重複率の分母

通常は CROSS (B) の上位15件、--json では全ファイルを表示します。
例  ctxguard rereads --json | jq '.files[:5]'

Codex と Claude Code の Read や単純な cat、head、tail、sed -n を対象にします。
1回の呼び出しで先頭16件まで、各2 MiB 以下のテキストを照合します。
検索結果や省略されて照合できない範囲は含みません。ゼロでも未計測の場合があり、
重複量だけから削減できるトークン数や費用は分かりません。`},
	{"handoff", "[--session <ref>] [--lock]", "作業を区切る前に、要件と検証記録を保存する",
		`元の依頼、作業ツリーの状態、参照先、検証結果、外部ジョブを記録します。
自動再開が有効なら、同じ作業ツリー・ブランチで次のセッションに引き継ぎます。
--lock は保存時に対象を LOCKED にします。強制停止の有無は設定に従います。

例  ctxguard handoff --session codex:abc123`},
	{"resume", "[--raw-json]", "新しいセッションで、直近の引き継ぎを読む",
		`現在の作業ツリーとブランチに対応する最新の記録を Markdown で表示します。
--raw-json で元の JSON を表示します。記録がなければ終了コードは 1 です。
ファイルの復元やジョブの再実行は行いません。記録後の変更と実行状況は再確認してください。`},
	{"job", "<job_id> <artifact_path> [--status <state>] [--session <ref>]", "外部ジョブの出力先を引き継ぎに含める",
		`ジョブの起動や監視は行いません。同じ ID の登録は更新します。
--status の既定値は running です。待機中なら queued を指定します。
Pueue 連携が有効な場合、対象リポジトリのジョブは引き継ぎ時に自動収集します。

例  ctxguard job train42 output/run42/metrics.csv --status running`},
	{"check", "[options]", "要件と成果物の差分を別のモデルで照合する",
		`  --dry-run              監査モデルを呼ばず対象件数などを確認する
  --files <path> ...     作業側の候補をリポジトリ相対パスで指定する
  --requirement <text>   引き継ぎにある元の依頼を今回だけ置き換える
  --test-cmd <command>   一時ディレクトリでテストを実行する
  --source-harness <id>  監査先の選択に使う依頼元を指定する
  --auditor-harness <id> 監査先を指定する（codex、claude、agy）
  --model <name>         監査モデルを指定する

--dry-run でも --test-cmd は実行します。通常の監査では要件、差分、テスト結果を
監査先に渡します。--files は比較元を絞らないため、差分に指定外の削除が含まれ得ます。
設定によっては監査先の失敗時に別のモデルを呼びます。

例  ctxguard check --dry-run
判定は JSON の verdict で確認します。FAIL は終了コード 1 です。
INCOMPLETE は終了コード 0 でも監査未完了です。`},
	{"extend", "[--session <ref>]", "稼働時間とツール回数の上限を一度だけ延長する",
		`人間が別の端末で実行します。延長幅は設定に従います。
トークンと圧縮回数の上限は変わりません。LOCKED のセッションは延長できません。`},
	{"unlock", "[--session <ref>]", "指定セッションの強制停止を解除する",
		`人間が別の端末で実行します。以後そのセッションの使用量による強制停止を解除します。
引き継ぎの自動保存と履歴の読み取り制限は継続します。`},
	{"allow-history", "[--session <ref>] [--ttl-minutes <n>]", "過去の履歴の読み取りを一時的に許可する",
		`人間が別の端末で実行します。--ttl-minutes には分単位で正の整数を指定します（既定20分）。
再読量の集計や引き継ぎの参照に、この許可は不要です。`},
	{"hook", "<codex|claude|agy> <event>", "フックのイベントを標準入力の JSON から処理する",
		`エージェント連携用です。イベントに応じてセッション記録を更新し、実行可否などを返します。`},
	{"statusline-tap", "<harness>", "標準入力の JSON からステータス表示を生成する",
		`ステータスライン連携用です。claude と agy は入力にある使用率を記録します。
例  ctxguard statusline-tap claude < status.json`},
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "ctxguard  セッションの使用量を確認し、作業を引き継ぐ")
	fmt.Fprintln(w, "\n使い方  ctxguard <command> [options]")
	for _, topic := range helpTopics {
		switch topic.name {
		case "status":
			fmt.Fprintln(w, "\n確認と引き継ぎ")
		case "extend":
			fmt.Fprintln(w, "\n人間が別の端末で実行する操作")
		case "hook":
			fmt.Fprintln(w, "\nエージェント連携用")
		}
		fmt.Fprintf(w, "  %-16s %s\n", topic.name, topic.purpose)
	}
	fmt.Fprintln(w, "\n詳細  ctxguard help <command> または ctxguard <command> --help")
	fmt.Fprintln(w, "例    ctxguard help rereads")
}

func printCommandHelp(name string, stdout, stderr io.Writer) int {
	for _, topic := range helpTopics {
		if topic.name == name {
			fmt.Fprintf(stdout, "%s\n\n使い方  ctxguard %s %s\n\n%s\n", topic.purpose, name, topic.args, topic.detail)
			switch name {
			case "handoff", "job", "extend", "unlock", "allow-history":
				fmt.Fprintln(stdout, "\n"+sessionHelp)
			}
			return 0
		}
	}
	fmt.Fprintf(stderr, "ctxguard: unknown subcommand %q\n", name)
	return 2
}
