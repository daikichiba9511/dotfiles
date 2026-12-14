---
name: ctxguard-handoff
description: "現在セッションの機械生成ハンドオフ（ctxguard handoff）を即時保存する。/ctxguard-handoff と明示されたときに使う。"
disable-model-invocation: true
---

# ctxguard-handoff

1. `ctxguard handoff` の対象を確認する。指定がなければ `ctxguard status` で作業ディレクトリと対象を照合し、並行作業時は先頭列の識別子を `--session` に渡す。対象が不明なときは別のセッションを選ばない。`--lock` は明示された場合だけ付ける。
2. 保存されたハンドオフファイルのパスと ID を報告し、新セッションで `/ctxguard-resume`（または `ctxguard resume`）から再開できる旨を簡潔に伝える。
3. 引き継ぎのために会話要約や次の作業案をリポジトリに書かない。別途依頼された調査成果は、根拠を確認した上で独立した文書として残す。
