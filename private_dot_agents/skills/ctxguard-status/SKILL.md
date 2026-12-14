---
name: ctxguard-status
description: "現在の ctxguard セッション状態・コンテキスト使用率・アクティブ時間・ツール実行回数を確認する。/ctxguard-status と明示されたときに使う。"
disable-model-invocation: true
---

# ctxguard-status

1. ユーザーから `--all`（または全リポジトリ対象）の指定があれば `ctxguard status --all`、指定がなければ `ctxguard status` を実行する。
2. 出力をもとに、対象の状態、コンテキスト使用率とトークン数、稼働時間、ツール回数を簡潔に報告する。`HANDOFF_READY` は引き継ぎの準備ができた状態。終了済みの記録も含むため、最新の行だけで対象を断定しない。
3. 延長や履歴許可が必要な状態であってもエージェントからは実行せず、人間が別ターミナルから `ctxguard extend` / `ctxguard allow-history` を実行するよう案内する。
