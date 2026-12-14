---
name: ctxguard-check
description: "成果物限定の第三者監査（ctxguard check）を実行し、異ベンダーモデルによる不整合指摘とテスト結果をそのまま報告する。/ctxguard-check と明示されたときに使う。"
disable-model-invocation: true
---

# ctxguard-check

1. 依頼された範囲で `ctxguard check` を実行する。`--dry-run` でも `--test-cmd` は実行される。外部監査時は要件、差分、テスト結果の送信範囲を確認する。`--files` で指定したファイル以外も比較元の削除として差分に含まれ得る。
2. 出力された JSON（`verdict`、指摘事項、独立テスト結果など）を要約・整理して、忖度や推測を混ぜずに事実ベースで報告する。
3. `INCOMPLETE` は終了コードが0でも未完了として扱う。`FAIL` の指摘は実コードで確認し、修正の依頼もあれば修正して再検証する。
