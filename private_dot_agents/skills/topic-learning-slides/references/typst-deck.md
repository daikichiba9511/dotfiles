# Typst 組版と検査 (Phase 3)

## 1. 書式・色・文字サイズの下限

16:9 の Typst/Polylux スライドを `slides/theme.typ` の `setup-deck` で組む。既定フォントは以下 (macOS では `brew install --cask font-biz-udpgothic font-hackgen-nerd`)。環境都合で差し替える場合は `setup-deck` の引数で指定し、依頼者へ伝える。

| 用途 | 既定フォント |
|---|---|
| 日本語本文 | `BIZ UDPGothic` |
| 数式 | `New Computer Modern Math` |
| コード | `HackGen35 Console NF` |

### 配色と面の塗り
- **白地基調 (`paper`)**: 表紙・節扉・箱・表見出し・補足は白地＋細い線 (`rule-blue`) で軽く保つ。
- **ネイビー (`navy`, `blue`)**: 表題・主張・見出し・構造要素に使う。
- **オレンジ (`orange`, `pale-orange`, `orange-on-pale`)**: 意味の強調 (注目段階、選んだ値、ボトルネック、変えた変数、失敗経路) に限り、**1 枚の図で 1 か所**にとどめる。下線は使わず、グレースケールでも構造が読めるようにする。

### 文字サイズと密度
- 本文のいちばん大きな文字は主張 (`claim`: 21〜22 pt) とし、上端の節名・表題 (11〜13 pt) と張り合わせない。
- 説明文は 15〜17 pt、図ラベルと表は 12〜14 pt、出典とフッターは 8.5〜9.5 pt。
- **絶対下限**: 収めるために説明文を 14.5 pt 未満、図ラベルを 11 pt 未満にしない。収まらないならスライドを分ける。

## 2. `slides.typ` 初期化と `theme.typ` 公開 API

`slides/slides.typ` の冒頭で 3 ファイルを読み込み、`setup-deck` に渡す。これで配色・フォント・フッター・出典自動解決が一括設定される。

```typst
#import "theme.typ": *

#show: setup-deck.with(
  plan: toml("../plan.toml"),
  sources: csv("../sources.csv", row-type: dictionary),
  claims: csv("../claims.csv", row-type: dictionary),
)
```

### スライド枠関数 (すべて `plan.toml` の `[[pages]]` に対応する `id: "P-xx"` を必須指定)

| 関数 | 既定 `role` | 主な引数と用途 |
|---|---|---|
| `title-slide(title, question, meta, id:)` | `title` | 白地の表紙 |
| `statement-slide(body, kicker:, note:, id:, role:, claims:)` | `overview` | 問いや結論の 1 文スライド |
| `section-slide(number, name, question, figure:, id:)` | `section` | 節扉 (以降の見出し節名も自動更新) |
| `explainer(title, point, explanation, id:, role:, claims:, representation:, note:, source:, lead:, quiet:)` | `explain` | 標準の解説スライド。文章のみは `quiet: true` |
| `lesson(title, body, id:, role:, claims:, source:, quiet:)` | `explain` | 目次 (`agenda`) 等を組む汎用枠 |
| `question-slide(title, scenario, prompt, id:, focus:, note:)` | `question` | 理解確認の問い (答え先出し禁止) |
| `answer-slide(title, conclusion, explanation, id:, for-id:, claims:, representation:, note:, source:)` | `answer` | 理解確認の解答 (`for-id` で直前の問いを指定) |
| `sources-slide(id:, title:, intro:, slice:)` | `sources` | 参照済み出典を `sources.csv` から自動描画 (多数時は `slice: (0, 8)` 等で分割) |

- 扉を置かない区切り (まとめ・付録・出典など) では `#set-section([まとめ])` で上端の節名を切り替える。
- **根拠と出典の結び付け**: `role` が `explain` / `answer` のスライドには根拠となる `claims: ("C-001", ...)` を必ず渡す。下端の出典表示 (`[S-001]`) と末尾の `#sources-slide` は `claims.csv` と `sources.csv` から自動生成される。特定の文や図に出典印を添えたいときだけ `#source-mark("S-001")` を併用する。

### 視覚部品関数
- `tone("normal" | "focus" | "fade")`: 全体図・枠の色辞書 `(fill, stroke, text, label)` を返す。
- `zone(label, body, state:, inset:)` / `stage(title, body, active:)` / `roadmap(items, active:)` / `agenda(items, extra:)`
- `myth-fact(myth, fact, myth-label:, fact-label:)` / `recap(items, new:, size:)`
- `data-table(columns, hot:, ..cells)` + `th(body)` / `trace-table(columns, header, rows)`
- `eq-note(equation, above:, below:)` / `derivation(steps, size:)` (各 step は `(式, 理由)` または `(expr:, note:, hot:)`)
- `lanes(names, span:, ticks:, unit:, items:, width:, gap:, label-width:, size:)` + `lane-msg` / `lane-bar` / `lane-mark` / `lane-range`

### 図の読み方を添える例

`explainer` の `point` に結論、`explanation` に見る箇所と理由、`representation` に図を置く。次は二つの処理を同時に始め、それぞれの所要時間は変わらないと仮定した例。ページと主張の ID は資料に合わせる。

```typst
#explainer(
  [並列処理の所要時間],
  [3秒と5秒の処理を同時に始めると、両方が終わるのは5秒後だ。],
  [3秒の目盛りで終わるのは処理Aの帯だけだ。処理Bも同じ時間に3秒分進んでいるので、残りは2秒になる。],
  id: "P-05", claims: ("C-001",),
  representation: lanes(([処理A], [処理B]),
    span: (0, 5), ticks: (0, 1, 2, 3, 4, 5), unit: [秒], size: 14pt,
    items: (
      lane-range(0, 3, label: [二つの処理が同時に進む]),
      lane-bar(0, 0, 3), lane-bar(1, 0, 5),
    ),
  ),
)
```

### 解法を一枚にまとめる作例

解法を要約するときは [解法の全体図の作例](../assets/solution-map.typ) を開き、`slides.typ` の `topic-map` を題材に合わせて書き換える。作例は架空の出品を扱う。上段で二つのモデルの出力が一つの判定に合流し、下段で重みを変えたときの違いが分かる。実際の解法に合わせて経路や小図を組み替え、作例の数値や構成を引き継がない。

全体図は `#lesson([解法名], topic-map(), id: "P-03", role: "overview", claims: ("C-001",))` のようにページ幅を使って置く。ID と主張は資料に合わせる。節扉では `figure: topic-map(focus: "blend", detail: false)` のように上段だけを再掲し、加重平均の箇所を強調する。出力後は全体図のページだけを開いて、入力例から最終出力を追い、どの工夫で何が変わるか説明できるかを確かめる。

### 全体図から分割の詳細へ進む例

10日分の架空の売上記録を使う。テンプレートの `topic-map` を次の例に差し替える。全体図は `representation: topic-map()` で示し、節扉では `figure: topic-map(focus: 1)` で学習用データの箱を強調する。各論では「1〜8日目のデータで学習し、9〜10日目の予測を評価する」と説明し、`representation: periods` で全10日のうち学習に使う期間を示す。

```typst
#let topic-map(focus: none) = flow-strip([10日分の売上], (
  (via: [分ける], output: [学習用の8日分]),
  (via: [学習・予測], output: [2日分の予測値]),
), focus: focus)

#let periods = split-bar(
  (label: [学習（1〜8日目）], count: 8),
  (label: [検証（9〜10日目）], count: 2),
  unit: [日], focus: 0,
)
```

- `flow-strip(input, steps, focus:)` の各段に操作名 `via` と結果 `output` を書く。`focus` は入力を0として箱を数える。操作名は短い言葉にする。
- `split-bar(left-part, right-part, unit:, focus:)` は二つの正の値から帯の幅と表示値を決める。`focus` は左が0、右が1。どちらの部品も `focus` を省略すれば強調しない。帯の全幅は二つの合計を表す。合計が異なる帯を同じ幅で並べたときに比べられるのは割合だけである。
- アイコンや出力画像は利用条件を確認し、`slides/figs/` に置く。対象名を近くに添え、画像が根拠になる場合は対応する主張を `claims:` に渡す。元資料の図解をそのまま転用しない。

## 3. 外部計算プロット (Python SVG) の規約

連続感度曲線・分布・誤差帯・等高線を Python (`uv run --with matplotlib ...` 等) で描く場合、生成スクリプトを `$ws/scripts/` に保存し `$ws/slides/figs/*.svg` に出力して `#image("figs/xxx.svg", width: ...)` で貼る。見た目を揃えるため次を守る。

- 背景透過 (`transparent=True`)、上・右スパイン非表示、グリッドは `#c2cfdf` (`rule-blue`) の `0.6pt`。
- 基準系列・枠線は `#1b4a8c` (`navy`) または `#57636f` (`muted`)。**注目する 1 系列・閾値・誤差領域のみ `#e07a1f` (`orange`) / 塗り `#fdeedd` (`pale-orange`)**。
- 図内にタイトルを入れない (スライドの `claim` と重複する)。軸ラベルに単位・記号を入れ、貼付時に 12 pt 相当で読める文字サイズにする。

## 4. 機械検査と全ページ目視

```sh
uv run --python 3.12 "$skill/scripts/check_deck.py" "$ws"
```

`check_deck.py` は標準ライブラリと `typst eval` (メタデータ取得) で次を検証し、問題があれば終了コード 1 を返す。

- `plan.toml` / `sources.csv` / `claims.csv` の構文、ID 形式・重複、値域、残存 `TODO`
- 論点 ↔ 主張の双方向カバレッジ、Q&A ペアの隣接・`for_page`・全論点カバー
- コンパイル成功、フォント欠落なし、PNG (`reviews/renders/page-*.png`) と一覧画像 (`contact.png`) の生成
- 実スライドの `(id, role)` 列と `plan.toml` の順序一致、全スライドの文字溢れ改ページなし (`start.page == end.page`)
- 全 `main` 主張の本編反映、全 `detail` 主張の付録反映、`excluded` 非使用、参照済み全出典の `#sources-slide` 描画

機械検査が通っても目視は省かない。`contact.png` と全ページ画像を開き、次を確かめる。

- 主張・本文・図ラベル・数式・出典が読める大きさで、切れ・重なり・1 文字改行がないか
- 本文を隠しても図から操作の順序や比較する箇所を読み取れるか。帯の比率は元の値と合っているか。色を除いてもラベルや枠から区別できるか
- 解説で示した箇所が図の中ですぐに見つかり、なぜその結論になるかを読者が自分で説明できるか
- 全体図と各論を並べたとき、同じ対象を迷わず追えるか。詳しく描いた箇所がページの問いに答えているか
- `claims` に紐付けた主張内容とスライド本文・図の意味が一致し、根拠の強さ (事実/著者報告/推論/未取得) が読者に伝わるか
- `question-slide` に答えの先出しがなく、直前の例の単なる数値替えで解けないか
- `contact.png` 全体で、全体像 → 各論 → 理解確認 → まとめのリズムが見え、詳細事例が本編より目立っていないか
