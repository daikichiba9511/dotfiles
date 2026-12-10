---
name: ctxguard-check
description: "成果物限定の第三者監査（ctxguard check）を実行し、異ベンダーモデルによる不整合指摘とテスト結果をそのまま報告する。/ctxguard-check と明示されたときに使う。"
disable-model-invocation: true
---

# ctxguard-check

1. ユーザーからの追加指定（`--test-cmd`, `--files`, `--requirement`, `--dry-run`, `--auditor-harness`, `--model` 等）があればそのまま引き継いで `ctxguard check ...` を実行する。
2. 出力された JSON（`verdict`、指摘事項、独立テスト結果など）を要約・整理して、忖度や推測を混ぜずに事実ベースで報告する。
3. `verdict` が `FAIL` だった場合は、指摘された箇所を実コードで確認し、修正に進むかユーザーへ確認する（同時に修正指示が出ている場合はそのまま修正・再検証する）。
