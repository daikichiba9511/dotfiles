---
name: ctxguard-handoff
description: "現在セッションの機械生成ハンドオフ（ctxguard handoff）を即時保存する。/ctxguard-handoff と明示されたときに使う。"
disable-model-invocation: true
---

# ctxguard-handoff

1. ユーザーから `--lock` や `--session <ref>` の指定があればそのまま付与して `ctxguard handoff ...` を実行する（指定がなければ `ctxguard handoff`）。
2. 保存されたハンドオフファイルのパスと ID を報告し、新セッションで `/ctxguard-resume`（または `ctxguard resume`）から再開できる旨を簡潔に伝える。
3. 汚染防止のため、ハンドオフ用の要約メモや次アクション提案ファイルをリポジトリ内へ作成しない。
