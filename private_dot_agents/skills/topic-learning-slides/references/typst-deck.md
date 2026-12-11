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
- `claims` に紐付けた主張内容とスライド本文・図の意味が一致し、根拠の強さ (事実/著者報告/推論/未取得) が読者に伝わるか
- `question-slide` に答えの先出しがなく、直前の例の単なる数値替えで解けないか
- `contact.png` 全体で、全体像 → 各論 → 理解確認 → まとめのリズムが見え、詳細事例が本編より目立っていないか
