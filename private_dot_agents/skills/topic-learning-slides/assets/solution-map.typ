// slides.typ の topic-map と差し替える作例。説明用に作った架空のスコアを使う。
#let topic-map(focus: none, detail: true) = {
  let photo = 0.8
  let title = 0.4
  let cutoff = 0.65
  let score(a, b) = (a * photo + b * title) / (a + b)
  let display(value) = calc.round(value, digits: 2)
  let decision(value) = if value >= cutoff { [要確認] } else { [確認不要] }
  let result = score(3, 1)
  let equal = score(1, 1)
  set text(size: 13pt, fill: ink)
  set block(spacing: 0pt)
  let node(key, body, rows: 1) = {
    let st = tone(if focus == key { "focus" } else { "normal" })
    grid.cell(rowspan: rows, fill: st.fill, stroke: st.stroke, inset: 6pt, align: center + horizon, body)
  }
  let heading(body) = text(size: 13pt, weight: "bold", fill: navy, body)
  let meter(value) = grid(
    columns: (1fr, 28pt), gutter: 6pt, align: left + horizon,
    block(width: 100%, fill: pale-blue, block(width: value * 100%, height: 9pt, fill: blue)),
    text(weight: "bold", fill: navy)[#value],
  )
  let mug = cetz.canvas(length: 1pt, {
    import cetz.draw: *
    circle((10, 1), radius: 6, stroke: 2.5pt + navy)
    rect((-10, -9), (10, 10), fill: blue, stroke: none, radius: 2)
    line((-7, 7), (7, 7), stroke: 1pt + white)
  })
  let merge = cetz.canvas(length: 1pt, {
    import cetz.draw: *
    line((0, 28), (12, 28), (12, -28), (0, -28), stroke: 1pt + navy)
    line((12, 0), (30, 0), stroke: 1pt + navy, mark: (end: ">", fill: navy))
  })
  let arrow = text(size: 17pt, fill: navy)[→]
  if detail {
    claim([画像と商品名のスコアを組み合わせて、確認が必要な出品を選ぶ。])
    v(19pt)
  }
  grid(
    columns: (1fr, 18pt, 1.25fr, 32pt, 1fr, 18pt, 1fr),
    rows: (auto, 48pt, 48pt), column-gutter: 5pt, row-gutter: 8pt, align: center + horizon,
    heading[同じ出品の情報], [], heading[モデルの出力], [], heading[加重平均], [], heading[判定],
    node("input", [#box(baseline: 4pt, mug) #h(4pt)画像]), arrow,
    node("models", [画像モデル #v(4pt) #meter(photo)]),
    grid.cell(rowspan: 2, merge),
    node("blend", rows: 2, [
      #heading[重み 3 対 1]
      #v(8pt)
      #text(size: 19pt, weight: "bold", fill: navy)[#display(result)]
    ]),
    grid.cell(rowspan: 2, arrow),
    node("decision", rows: 2, [
      #text(size: 12pt)[しきい値 #cutoff]
      #v(8pt)
      #heading(decision(result))
    ]),
    node("input", [「青いマグ」]), arrow,
    node("models", [商品名モデル #v(4pt) #meter(title)]),
  )
  if detail {
    v(17pt)
    grid(
      columns: (1.1fr, 1fr), gutter: 18pt, inset: 12pt, stroke: (top: 1pt + rule-blue),
      [
        #heading[画像のスコアに商品名の3倍の重みを付ける]
        #v(10pt)
        #split-bar((label: [画像], count: 3), (label: [商品名], count: 1), focus: if focus == none { 0 })
        #v(10pt)
        (#photo × 3 + #title × 1) ÷ 4 = #display(result)
      ],
      [
        #heading[同じ出品で重みだけを変えた場合]
        #v(9pt)
        #grid(
          columns: (1fr, 1fr, 1fr), inset: (y: 5pt), align: center,
          stroke: (x, y) => if y == 0 { (bottom: 0.7pt + rule-blue) },
          heading[画像 対 商品名], heading[加重平均], heading[判定],
          [1 対 1], [#display(equal)], decision(equal),
          [3 対 1], [#display(result)], decision(result),
        )
      ],
    )
    v(5pt)
    text(size: 12pt, fill: muted)[架空の例。加重平均が #cutoff 以上なら要確認とする。正解が分からないため、どちらの重みが正確かは判断できない。]
  }
}
