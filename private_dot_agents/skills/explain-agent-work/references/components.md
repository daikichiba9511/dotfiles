# 教材の部品

本文、コードフェンス、出典は `issue.md` に書く。部品を置く段落に `<!-- part: 名前 -->` を単独行で置き、前後に空行を入れる。同じ名前を隣の `parts.yaml` に定義する。ビルド後のブラウザ版と単一 HTML では部品が表示され、`github.md` では式・図の読み取り結果・各選択肢の結果・解答を Markdown で読める。

## 式とその根拠

```yaml
flux:
  type: equations
  rows:
    - tex: 'd\Phi_E=E\cos{orange|\theta|}\,{blue|dA|}'
      why: 内積の定義を使う。{orange|角 θ|} から法線方向の成分を求め、{blue|面積 dA|} を掛ける。
```

本文には `<!-- part: flux -->` と書く。1行ごとに LaTeX の `tex` と、その変形に使った定理・条件・定義を表す `why` を組にする。通常の式は黒字で表示する。必要な項だけ `{blue|…|}` と `{orange|…|}` で囲む。同じ記号を注釈にも書くと、色を使わない GitHub 本文でも対応が分かる。

## 条件を変える・理解を確かめる

```yaml
radius:
  type: choices
  prompt: ガウス面の半径を変えると、包む電荷はどう変わるか
  bars: [全電荷に対する割合]
  options:
    - {label: 半径の半分, result: 体積は球全体の 1/8 になる。, values: [0.125]}
    - {label: 球の表面, result: 全電荷を包む。, values: [1]}
check:
  type: quiz
  items:
    - title: 中心付近の電場
      ask: 測定半径を半分にすると、球内の電場は何倍になるか。
      answer: 半分になる。包む電荷は 1/8、ガウス面の面積は 1/4 なので、その比は 1/2 になる。
```

`choices` は各条件の `label` と `result` だけでも使える。棒を描く場合は `bars` に並べた量の順に、0〜1 の値を各条件の `values` に入れる。値には測定値か計算値を使い、「近さ」や「確からしさ」のような目分量の評価を数値にしない。同じ位置の画素を比較する場合は `pixels` に行名を指定し、各行の輝度を `values: [[0, 0.5], [0.5, 1]]` のように渡す。文字列の一部分を示す場合は `cells` に文字列を指定し、各条件の `selected` に両端を含む添字の組を置く。選択が空の条件では `selected` を省く。応答ヘッダーなどの一行は `code` に書ける。

`quiz` の各問は見出し `title`、問い `ask`、理由を含む答え `answer` で構成する。開く前の手掛かりを付ける場合は `reveal` に書く。問いと答えには Markdown の強調やインラインコードを使える。

## データから描く図

読者が図から何を読み取るかで型を選ぶ。共通して `figure` に図番号、`title` に図の読み上げ名、`caption` にこの図から言えることを書く。次の例はすべて[作図見本の入力](../examples/figure-gallery/parts.yaml)からビルドできる。[見本の本文](../examples/figure-gallery/issue.md)で、同じ題材に異なる図を当てた理由を読める。

| 読者に答えてほしい問い | 型 | 固有の入力 |
| --- | --- | --- |
| 向きのある量のうち、どの成分が効くか | `vector` | `axes: [x, y]`、`components: [3, 4]`、`unit: N/C`。直交する2成分を同じ縮尺で描き、長さを計算する。 |
| 入力が増えると値はどんな傾きで変わるか | `line` | `axes: [位置 (m), 電位 (V)]`、`points: [[0,12], [1,9], [2,6]]`。x の昇順で点を渡す。任意の `focus: 1` で2番目の点を塗りつぶす。 |
| 演算は配列のどこを参照するか | `matrix` | `values: [[2,4], [6,8]]`。任意の `window: [0,1,2,1]` は先頭行・列・高さ・幅の順で右列を囲む。行と列は0始まり。 |
| どの順で処理すると目的の出力になるか | `flow` | `steps: [入力, 特徴, 出力]`、`links: [畳み込み, 間引き]`。任意の `focus: 1` は2本目の矢印の説明を強調する。 |
| 判断の後に何を実行し、どこへ戻るか | `flowchart` | `nodes` に処理の名前、`edges` に `[出発ID, 到着ID, 条件ラベル]` を置く。HTML は自動配置した静的な図、GitHub 本文は同じ経路の Mermaid 図になる。 |
| どの位置を残すとどう見えるか | `sampling` | `height: 4`、`stride: 2`、`samples: [{label: 元画像, bits: '01010101'}]`。出力画素は指定した間隔から計算する。 |
| 条件を一つ変えると、対象ごとにどれだけ値が動くか | `comparison` | `axis: 平均絶対差`、`conditions: [処理前, 処理後]`、`rows: [[縞,1,0], [段差,0.5,0.25]]`。二つの値を全行共通の横軸に置く。 |
| 誰が誰に何を渡し、いつ応答するか | `sequence` | `actors: [端末, 配信元]`、`messages: [[端末, 配信元, 要求], [配信元, 端末, 応答]]`。上から順に描く。同じ参加者を送受信先にすると自己呼び出しになる。 |
| 指定した区間には何がいくつ含まれるか | `range` | `cells: '0123456789ABCDEF'`、`selected: [4, 9]`、`unit: バイト`。添字の両端を含めて数える。 |
| 一つの判断からどの結果を選ぶか | `decision` | `subject: 範囲取得`、`branches: [[重なりあり, 部分を返す], [重なりなし, 範囲外]]`。条件と結果を同じ行で結ぶ。 |

一本道の処理を並べるときは `flow`、一つの条件と結果を対応させるときは `decision`、条件ごとに異なる処理を実行し、その先の合流や繰り返しも追うときは `flowchart` を選ぶ。

```yaml
download:
  type: flowchart
  figure: 1
  title: すべての切片を読み終えるまで
  caption: 未取得部分が残る間は同じ要求処理に戻る。
  nodes:
    start: [terminal, 開始]
    read: 次の切片を取得
    more: [decision, 未取得あり？]
    done: [terminal, 完了]
  edges: [[start, read], [read, more], [more, read, はい], [more, done, いいえ]]
```

`nodes` の文字列は処理の長方形、`[decision, ラベル]` は判断のひし形、`[terminal, ラベル]` は開始・終了の楕円になる。条件ラベルは省略できる。HTTP ステータスのような数値も条件ラベルに使える。

分野固有の作図には `<!-- include: field.html -->` を使える。HTML 断片は英数字・ハイフン・アンダースコアの名前にし、図の読みどころを `figcaption` に書く。共有用の Markdown は図の代替テキストとキャプションを使う。

実際の入力は[帯電球](../examples/charged-sphere/parts.yaml)、[ストライド付き畳み込み](../examples/strided-convolution/parts.yaml)、[HTTP の範囲指定](../examples/http-range/parts.yaml)にある。
