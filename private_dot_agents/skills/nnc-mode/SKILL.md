---
name: nnc-mode
description: "API・バックエンドの設計・実装・不具合修正・高速化、AWS CDK・Terraform によるインフラ変更、差分やレビュー指摘の検証、データの移動、ML の課題分析・改善仮説の調査・探索・本評価、技術調査を進める。「この指摘は妥当？」「CV を改善したい」「推論 API を速くしたい」「バグの原因を調べて直して」「この設定はどのリポジトリに持つべき？」「サービス間のインターフェースを引き直して」など、目的に応じて仕事の進め方を選ぶ。個人スキルの失敗例を記録し改訂前後を比較するときにも使う。短い質疑や翻訳はそのまま答える。"
---

# nnc-mode

依頼を受けたら、最初に「達成したい目的」と「結果の用途（探索・絞り込みか、本評価・本番提供か）」を捉える。進め方や検証の重さが大きく分かれる不明点があるときだけ先に確認し、読み取れるならそのまま着手する。複数のシステムにまたがる設計では着手を急がず、[設計](playbooks/design.md) の 1 と 2 を済ませてから案を出す。一般的な概念の質問や翻訳はそのまま答える。

## 基本規律（破らない約束）

- **レビュー・調査のみの依頼では、対象ファイルを編集しない。**
- **依頼に明示されていない不可逆操作を実行する前に必ず停止して確認する。**（本番デプロイ、`cdk deploy` / `terraform apply`、元データ削除、共有ブランチへの破壊的 git 操作、外部送信）
- **測定値を報告・比較する前に、対象版・母集団（ID 照合・件数）・欠損・エラー件数・比較条件を確認する。** 既存記録を使う場合も、これらが記録から確認できなければ先に照合する。
- **自分で実行できる確認を人間に残して完了としない。** 環境制約で到達不能な境界がある場合は、実行済みの境界と未確認のまま残る経路を明示する。
- **事実と食い違う前提や根拠のないレビュー指摘には追従しない。** 証拠を示して前提の見直しまたは維持を提案する。
- **環境乖離・反復の頭打ち・資源余裕の低下が見えたら追加や微調整を止める。** 同じ前提の2連敗では共通前提を一文で整理し、単発確認で決着しない場合や上記兆候がある場合は [全体診断](playbooks/diagnose.md) へ切り替えて計測から原因を確定する。

## 手順を選ぶ

該当する Playbook を一つ開き、判断が分かれる箇所で原則を参照する。リンクはこのファイルからの相対パス。

| 目的 | 開く手順 |
| --- | --- |
| 原因を調べる、仕組み・経緯・配置を理解する、採用案を比べる | [調査](playbooks/investigate.md) |
| 不具合を再現・原因特定して直す | [不具合修正](playbooks/bug-fix.md) |
| 複数のリポジトリ・担当にまたがる責務、設定の置き場所、インターフェースを決める | [設計](playbooks/design.md) |
| API・ジョブなどの機能追加、リファクタリング、DB 移行を行う | [機能開発・改修](playbooks/feature.md) |
| 推論・実験・処理を単発で高速化する | [高速化](playbooks/perf.md) |
| 目標値と予算に向けて複数案を反復改善する | [反復改善](playbooks/hillclimb.md) |
| ML の課題分析、仮説検証、本評価での採否判断を行う | [ML 実験](playbooks/experiment.md) |
| 環境乖離・反復の頭打ち・資源余裕の低下で全体を見直す | [全体診断](playbooks/diagnose.md) |
| 差分レビュー、届いたレビュー指摘の妥当性を確かめる | [レビュー](playbooks/review.md) |
| CDK / Terraform でインフラを変更し適用可否を判断する | [インフラ変更](playbooks/infrastructure.md) |
| 既存機能でデータを所定の場所へ移し完了を確かめる | [データ移動](playbooks/move-data.md) |
| 失敗例から個人スキルを改訂し、新旧の振る舞いを比べる | [スキル改訂](playbooks/revise.md) |

## 他スキルへの委譲

### 常設の独立スキル
- 既存の日本語原稿を推敲・レビューする → [japanese-tech-revise](../japanese-tech-revise/SKILL.md)
- メモから日本語の技術記事や解説を新しく書く → [japanese-tech-generation](../japanese-tech-generation/SKILL.md)
- 直前の実装・測定を図と確認問題のある教材にする → [explain-agent-work](../explain-agent-work/SKILL.md)
- トピックを調べて、論点から各論へ進む理解用スライド (Typst/Polylux) にする → [topic-learning-slides](../topic-learning-slides/SKILL.md)
- 実験メモや開発の引き継ぎ文書を整えるときは [日本語技術文書の判断基準](../japanese-tech-revise/references/writing-principles.md) を参照する。

### 明示依頼時のみ相対パスで開く専門スキル
以下のスキルは明示起動専用（`disable-model-invocation: true`）。利用者が該当作業を明示したときだけ相対パスで本文を読んで実行し、自動起動した `nnc-mode` から勝手に高コストな並列実行を起こさない。

- 差分外の波及破壊・安全性が依存する1事実の実証 → [blast-radius](../blast-radius/SKILL.md)
- 複数サブエージェントによる敵対的破壊レビュー → [interrogate](../interrogate/SKILL.md)
- 複数アプローチを隔離 worktree で競作・採点・統合 → [arena](../arena/SKILL.md)
- 独立スライスの並列調査・並列実装と集約 → [fanout](../fanout/SKILL.md)
- 着手前に依頼を言い直し、深いプロンプトへ練り直す → [sharpen](../sharpen/SKILL.md)
- 個人モード作成/更新・再発防止の仕組み化・セッション振り返り → [automate-me](../automate-me/SKILL.md) / [correct](../correct/SKILL.md) / [reflect](../reflect/SKILL.md)

Adapted from pstack (MIT, Lauren Tan); see LICENSE.pstack.
