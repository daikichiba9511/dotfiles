---
name: explain-agent-work
description: "Turn a specific coding agent statement, change, or run result into an illustrated textbook-style explanation with worked examples and comprehension questions. Produces a browser lesson and a self-contained GitHub Issue HTML artifact. Use for exploring the current work, including diagrams, derivations, or interactive demonstrations."
---

# エージェントの説明を手元で確かめる

直前の発言・差分・実行結果から、読者が自分で確かめたい問いを一つ決める。「再試行しても安全」なら、「同じ要求を二度送ると何件残るか」まで具体化する。実装や実行記録を調べ、観測した事実と推論を区別する。
規格、法令、論文の定義のように、文言そのものが結論を左右する資料は、要約ツールの出力から書かない。原文を取得して引用し、本文で言い換える箇所は原文と照らす。

## 原稿と部品を組む

保存先の指定がなければ `artifacts/explanations/<topic>/` を使う。次の二つのファイルを書く。

日本語の教材では、`issue.md` を書き始める前に [japanese-tech-generation](../japanese-tech-generation/SKILL.md) と、そこから参照する判断基準を読む。lint は書き終えたあとの表面の点検で、段落の順序や論の運びは検査しない。

- `issue.md` に `# 表題`、本文、言語名付きコード、出典を Markdown で書く。図・式・コードに同じ具体例を通し、予測した結果を実測値と照らし合わせる。参考にした一次資料は対応する主張のそばにリンクを置く。
- `parts.yaml` に必要な部品のデータだけを書く。本文の独立した段落に `<!-- part: flux -->` と置くと、その名前の部品が入る。[部品の書き方](references/components.md)には式と根拠、条件の切り替え、確認問題の最小例と、読者に何を読み取ってほしいかで引ける[作図の早見表](references/components.md#データから描く図)がある。既存の型で表せるときは、MathML や SVG を手書きする作業をビルドに任せる。

部品を使う教材には白地・青・オレンジの紙面が適用される。式は黒字を基本とし、項と注釈の対応を示す箇所にだけ同じ淡色を使う。レイアウトの選び方や固有の作図が必要なときは[紙面の型](references/textbook.md)を参照する。

教材固有の図や短い動画は本文と同じ場所の `<!-- include: model.html -->` で取り込める。メディアは `media/` 直下に置く。図にはキャプション、動画には何がどう変わるかの文章を付ける。ブラウザだけで使う計算や大きな動画は `<!-- browser: demo.html -->` に置く。HTML には内容を確認した断片を使用し、ログや外部コードはコードブロックで示す。単一 HTML に埋め込んだデータは読者も取り出せる。

## 理解を確かめる

通常は根拠付きの確認問題を三つ置く。条件を変えて予測する問い、観測から原因を推論する問い、モデルが使えない例を考える問いのように、異なる判断を試す。解答は読者が考えてから開ける形にする。回答を会話へ持ち帰る場合は[コピー用の部品](examples/rex-forward/answer.html)を使える。届いた回答の根拠を読み、必要な箇所を別の例で補足する。

## ビルドして渡す

`$skill` はこの `SKILL.md` のディレクトリ、`$doc` は教材ディレクトリを表す。
日本語の教材では、`issue.md` の具体例を図や式と突き合わせる。たとえば本文で「入力を1画素ずらした」と説明するなら、図でずらした位置も、式に代入した変位もその1画素を指すかを見る。別の例に移る箇所では、変えた条件を本文で示す。
HTML を生成する前に、次のコマンドを日本語の本文に実行する。指摘された表現を直すときは、図のラベルや式の記号が指す対象も照合する。

```sh
bun "$skill/../japanese-tech-generation/scripts/jp-readability.ts" lint "$doc/issue.md"
```

本文と部品がそろったら教材をビルドする。

```sh
bun "$skill/scripts/build.ts" "$doc"
```

Bun は初回ビルドで必要なパッケージを取得する。ブラウザでは `index.html`、GitHub Issue の Artifacts では `artifact.html` を開く。Issue 本文に貼るときは、部品を展開した `github.md` を使う。従来の `issue.md` と HTML 断片だけの教材では本文をそのまま貼れる。

単一 HTML を JavaScript 無効で開き、狭い幅と通常幅で図、式、コード、解説を確認する。各操作で予測どおりの値が表示されるかを確かめ、動画があれば再生する。SSH 経由の配信は [Rex のプレビュー手順](references/preview.md)に従う。GitHub への登録は依頼があったときに行う。[GitHub の Issue Artifacts](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/using-artifacts-with-issues)
