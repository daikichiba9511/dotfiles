#import "@preview/polylux:0.4.0": slide, toolbox
#import "@preview/cetz:0.3.4"

// ネイビー (navy、blue) は構造 (表題の帯、表紙、主張の線)、薄い青は面 (図の箱、補足)、オレンジは意味の強調 (注目する段階、選んだ値) に使う。
#let navy = rgb("#14284a")
#let blue = rgb("#2d5689")
#let ink = rgb("#18212e")
#let muted = rgb("#57636f")
#let faint = rgb("#a8b1bd")
#let paper = rgb("#fbfcfd")
#let pale-blue = rgb("#e9eff6")
#let rule-blue = rgb("#c2cfdf")
#let orange = rgb("#e07a1f")
#let pale-orange = rgb("#fdeedd")
// 小さな文字は背景とのコントラスト比 4.5 以上にするため、文字用のオレンジを背景ごとに分ける。
#let orange-on-pale = rgb("#a8520e")
#let orange-on-navy = rgb("#f4a259")

// metropolis-polylux の帯は本文の文字色で塗られるため、帯の色を本文と分けるには帯を作り直す。
// 帯の下端のオレンジの線は、この資料の見た目の目印として全ページに出す。
#let title-header = toolbox.next-heading(h => {
  show: toolbox.full-width-block.with(fill: navy, inset: 1em, stroke: (bottom: 2.5pt + orange))
  set align(horizon)
  set text(fill: white, size: 1.2em)
  strong(h)
})

#let apply-palette(body) = {
  // metropolis-polylux は下の余白が 1em で、フッターが本文の最下行と重なるため、下の余白を広げる。
  set page(header: title-header, fill: paper, margin: (top: 3em, bottom: 2.4em, rest: 1em))
  set text(fill: ink)
  show emph: it => text(fill: orange, it.body)
  body
}

#let title-slide(title, question, meta) = slide[
  #set page(header: none, footer: none, margin: 3em, fill: navy)
  #set text(fill: white)
  #set align(left + horizon)
  #text(size: 10pt, weight: "bold", fill: orange-on-navy)[理解用スライド]
  #v(0.55em)
  #text(size: 28pt, weight: "bold")[#title]
  #v(0.45em)
  #text(size: 18pt)[#question]
  #v(0.8em)
  #line(length: 72%, stroke: 2pt + orange-on-navy)
  #v(0.7em)
  #text(size: 10pt, fill: pale-blue)[#meta]
]

// 出典は本文から離し、スライドの下端に帯として置く。どのスライドでも同じ位置にあるので、読者は探さずに済む。
#let source-strip(body) = block(
  width: 100%,
  inset: (x: 0pt, top: 5pt),
  stroke: (top: 0.5pt + rule-blue),
  [
    #text(size: 8.5pt, weight: "bold", fill: blue)[出典]
    #h(0.6em)
    #text(size: 8.5pt, fill: muted)[#body]
  ],
)

#let lesson(title, body, quiet: false, source: none) = slide({
  set align(top)
  heading(level: 1, title)
  if quiet {
    v(0.36fr)
    body
    v(0.64fr)
  } else {
    v(0.2fr)
    body
    v(0.8fr)
  }
  if source != none {
    source-strip(source)
  }
})

#let claim(body, quiet: false) = if quiet {
  block(width: 90%)[
    #text(size: 18pt, weight: "bold", fill: navy)[#body]
  ]
} else {
  grid(
    columns: (3pt, 1fr),
    gutter: 10pt,
    rect(width: 3pt, height: 28pt, radius: 1.5pt, fill: blue),
    text(size: 19pt, weight: "bold", fill: navy)[#body],
  )
}

#let prose(body, quiet: false, width: 100%) = block(width: width)[
  #set text(size: if quiet { 16pt } else { 15.3pt })
  #set par(
    leading: if quiet { 0.86em } else { 0.76em },
    spacing: if quiet { 1.15em } else { 0.72em },
  )
  #body
]

#let supplement(body) = block(
  width: 100%,
  inset: (x: 9pt, y: 5pt),
  radius: 3pt,
  fill: pale-blue,
  [
    #text(size: 9.5pt, weight: "bold", fill: blue)[補足]
    #h(0.7em)
    #text(size: 10.5pt, fill: ink)[#body]
  ],
)

#let source-mark(id) = text(size: 8.5pt, fill: muted)[[#id]]

#let source-entry(id, title, location, inspected, retrieved, limitation) = block(
  width: 100%,
  inset: (y: 4pt),
  [
    #text(size: 10pt, weight: "bold", fill: navy)[[#id] #title]
    #linebreak()
    #text(size: 8.5pt, fill: muted)[#location · 確認範囲: #inspected · 取得日: #retrieved]
    #if limitation != none {
      linebreak()
      text(size: 8.5pt, fill: muted)[制約: #limitation]
    }
  ],
)

#let explainer(
  title,
  point,
  explanation,
  representation: none,
  note: none,
  source: none,
  lead: none,
  quiet: false,
) = lesson(title, [
  #if lead != none {
    lead
    v(0.6em)
  }
  #claim(point, quiet: quiet)
  #v(if quiet { 0.85em } else { 0.5em })
  #if explanation != [] {
    prose(
      explanation,
      quiet: quiet,
      width: if quiet and representation == none { 86% } else { 100% },
    )
  }
  #if representation != none {
    v(if quiet { 0.5em } else { 0.65em })
    representation
  }
  #if note != none {
    v(0.55em)
    supplement(note)
  }
], quiet: quiet, source: source)

// active: true は、その図で読者に注目してほしい段階に一つだけ付ける。
#let stage(title, body, active: false) = block(
  width: 100%,
  inset: (x: 10pt, y: 8pt),
  radius: 3pt,
  fill: if active { pale-orange } else { pale-blue },
  stroke: (bottom: 1.5pt + (if active { orange } else { rule-blue })),
  [
    #text(size: 11.5pt, weight: "bold", fill: if active { orange-on-pale } else { navy })[#title]
    #v(3pt)
    #text(size: 12.5pt, fill: ink)[#body]
  ],
)

#let quiet-step(number, title, body) = grid(
  columns: (20pt, 1fr),
  gutter: 9pt,
  align(right)[#text(size: 10pt, weight: "bold", fill: blue)[#number]],
  [
    #text(size: 11.8pt, weight: "bold", fill: navy)[#title]
    #h(0.55em)
    #text(size: 11.2pt, fill: muted)[#body]
  ],
)

// 抽象的な段階の地図。構成図を描けない題材で、全体図の代わりに使う。
// active に節の番号 (0 始まり) を渡すと、その節だけを強調し、残りを薄くする。
#let roadmap(items, active: none) = {
  let cells = ()
  for (i, item) in items.enumerate() {
    if i > 0 {
      cells.push(align(center + horizon, text(size: 14pt, fill: muted)[→]))
    }
    let on = active == i
    cells.push(block(
      width: 100%,
      inset: (x: 8pt, y: 6pt),
      radius: 3pt,
      fill: if on { pale-orange } else { pale-blue },
      stroke: (bottom: 1.5pt + (if on { orange } else { rule-blue })),
      text(
        size: 12pt,
        weight: "bold",
        fill: if on { orange-on-pale } else if active == none { navy } else { muted },
      )[#item],
    ))
  }
  let columns = (1fr,) + range(items.len() - 1).map(_ => (14pt, 1fr)).flatten()
  grid(columns: columns, gutter: 4pt, ..cells)
}

// 節の扉。左のネイビーの帯に番号と節の名前、右にその節で答える問いを 1 文で置く。
// figure には、全体図のうちこの節が扱う部分だけを強調したもの (focus) を渡す。
#let section-slide(number, name, question, figure: none) = slide[
  #set page(header: none, footer: none, margin: 0pt, fill: paper)
  #grid(
    columns: (28%, 1fr),
    rows: 100%,
    block(width: 100%, height: 100%, fill: navy, inset: (x: 1.6em, y: 2em))[
      #set align(left + horizon)
      #text(size: 64pt, weight: "bold", fill: orange-on-navy)[#number]
      #v(0.2em)
      #text(size: 20pt, weight: "bold", fill: white)[#name]
    ],
    block(width: 100%, height: 100%, inset: (x: 2.2em, y: 2.4em))[
      #set align(left + horizon)
      #text(size: 10pt, weight: "bold", fill: blue)[この節の問い]
      #v(0.4em)
      #text(size: 24pt, weight: "bold", fill: navy)[#question]
      #if figure != none {
        v(1.6em)
        figure
      }
    ],
  )
]

// 問いか結論を 1 文だけ置くスライド。kicker は「問い」「結論」のような短い札にする。
#let statement-slide(body, kicker: none, note: none) = slide[
  #set page(header: none, footer: none, margin: (x: 4em, y: 3em), fill: paper)
  #set align(left + horizon)
  #if kicker != none {
    text(size: 11pt, weight: "bold", fill: orange-on-pale)[#kicker]
    v(0.5em)
  }
  #block(stroke: (left: 4pt + navy), inset: (left: 1em, y: 0.3em))[
    #text(size: 30pt, weight: "bold", fill: navy)[#body]
  ]
  #if note != none {
    v(1em)
    text(size: 15pt, fill: muted)[#note]
  }
]

// よくある誤解を名指しして、正しい理解に置き換える。誤解は消して見せ、残すのは正しい方だけにする。
#let myth-fact(myth, fact, myth-label: [よくある理解], fact-label: [実際の挙動]) = grid(
  columns: (1fr, 1fr),
  gutter: 14pt,
  block(width: 100%, height: 100%, inset: 12pt, radius: 4pt, stroke: 0.8pt + rule-blue)[
    #text(size: 10.5pt, weight: "bold", fill: muted)[#myth-label]
    #v(4pt)
    #text(size: 15pt, fill: muted)[#strike(stroke: 1.2pt + muted)[#myth]]
  ],
  block(width: 100%, height: 100%, inset: 12pt, radius: 4pt, fill: pale-orange, stroke: (left: 3pt + orange))[
    #text(size: 10.5pt, weight: "bold", fill: orange-on-pale)[#fact-label]
    #v(4pt)
    #text(size: 15pt, weight: "bold", fill: ink)[#fact]
  ],
)

// 図の要素の見せ方。全体図を何度も出し、節ごとに扱う部分だけを強調して残りを薄くするときに使う。
// "normal" は焦点を決めない全体図、"focus" はいま扱う部分、"fade" は今は扱わない部分。
#let tone(state) = if state == "focus" {
  (fill: pale-orange, stroke: 1pt + orange, text: ink, label: orange-on-pale)
} else if state == "fade" {
  (fill: white, stroke: 0.5pt + rule-blue, text: faint, label: faint)
} else {
  (fill: pale-blue, stroke: 0.6pt + rule-blue, text: ink, label: blue)
}

// 表。hot に (列, 行) の組を渡すと、そのセルを答えとして強調する。行 0 は見出しの行である。
#let data-table(columns, hot: (), ..cells) = {
  set text(size: 13pt)
  table(
    columns: columns,
    inset: (x: 8pt, y: 6pt),
    stroke: (x, y) => if y == 0 { (bottom: 1pt + navy) } else { (bottom: 0.5pt + rule-blue) },
    fill: (x, y) => if y == 0 { pale-blue } else if (x, y) in hot { pale-orange } else { none },
    ..cells,
  )
}
#let th(body) = text(weight: "bold", fill: navy)[#body]

// 規則を上から順に照らし合わせる過程を、1 枚の表で見せる。
// 各行は (status, セル...) で、status は "miss" (合わない)、"hit" (ここで決まる)、"skip" (評価されない) のどれか。
#let trace-table(columns, header, rows) = {
  let verdict = (
    miss: text(fill: muted)[合わない],
    hit: text(weight: "bold", fill: orange-on-pale)[合う → ここで決まる],
    skip: text(fill: faint)[評価しない],
  )
  let cells = header.map(h => th(h)) + (th[判定],)
  for row in rows {
    let status = row.at(0)
    let color = if status == "skip" { faint } else if status == "miss" { muted } else { ink }
    cells += row.slice(1).map(c => text(fill: color)[#c])
    cells.push(verdict.at(status))
  }
  let hit-rows = rows.enumerate().filter(((i, r)) => r.at(0) == "hit").map(((i, r)) => i + 1)
  set text(size: 13pt)
  table(
    columns: columns + (auto,),
    inset: (x: 8pt, y: 7pt),
    stroke: (x, y) => if y == 0 { (bottom: 1pt + navy) } else { (bottom: 0.5pt + rule-blue) },
    fill: (x, y) => if y == 0 { pale-blue } else if y in hit-rows { pale-orange } else { none },
    ..cells,
  )
}

// 式の上下に、式の読み方を短い文で添える。above は前提、below は帰結や記号の意味に使う。
#let eq-note(equation, above: none, below: none) = align(center, block[
  #set align(center)
  #if above != none {
    text(size: 11.5pt, weight: "bold", fill: orange-on-pale)[#above]
    v(-2pt)
  }
  #text(size: 18pt)[#equation]
  #if below != none {
    v(-2pt)
    text(size: 11.5pt, fill: muted)[#below]
  }
])

// これまでに分かったことを積み上げる。new 以降の項目が、この節で新しく分かったことになる。
// new を渡さなければ、すべての項目を同じ強さで並べる。
#let recap(items, new: none, size: 15.5pt) = {
  set text(size: size)
  set par(leading: 0.7em)
  enum(
    spacing: 0.9em,
    body-indent: 0.7em,
    numbering: n => {
      let fresh = new != none and n - 1 >= new
      text(weight: "bold", fill: if fresh { orange-on-pale } else { blue })[#n]
    },
    ..items.enumerate().map(((i, item)) => {
      let fresh = new != none and i >= new
      if fresh { text(weight: "bold")[#item] } else if new != none { text(fill: muted)[#item] } else { item }
    }),
  )
}

// 複数の主体 (クライアント、ALB、アプリなど) の時間の流れを、横に並んだ線で描く。
// 時刻は左から右へ進む。主体をまたぐやり取りは斜めの矢印、時間の幅は線の上の帯、出来事は線の上の印で表す。
// items には lane-msg、lane-bar、lane-mark、lane-range で作った値を渡す。
#let lane-msg(from, to, label: none, hot: false) = (kind: "msg", from: from, to: to, label: label, hot: hot)
#let lane-bar(lane, from, to, label: none, hot: false) = (kind: "bar", lane: lane, from: from, to: to, label: label, hot: hot)
// side は印のラベルを置く側で、"below" か "above" を選ぶ。矢印やほかのラベルと重なるときに変える。
#let lane-mark(lane, at, symbol: "dot", label: none, side: "below", hot: false) = (kind: "mark", lane: lane, at: at, symbol: symbol, label: label, side: side, hot: hot)
#let lane-range(from, to, label: none) = (kind: "range", from: from, to: to, label: label)

#let lanes(names, span: (0, 60), ticks: none, unit: none, items: (), width: 22, gap: 1.6, label-width: 3.2, size: 12pt) = {
  let (t0, t1) = span
  // 主体の名前と、時刻 0 の印が重ならないように、線の始まりから少し空ける。
  let pad = 0.4
  let x(t) = label-width + pad + (t - t0) / (t1 - t0) * (width - pad)
  let y(lane) = -lane * gap
  let bottom = y(names.len() - 1) - 0.7
  set text(size: size)
  cetz.canvas(length: 1cm, {
    import cetz.draw: *
    for item in items.filter(it => it.kind == "range") {
      rect((x(item.from), 0.7), (x(item.to), bottom), fill: pale-orange, stroke: none)
      if item.label != none {
        content(((x(item.from) + x(item.to)) / 2, 0.95), text(size: 0.9em, weight: "bold", fill: orange-on-pale)[#item.label])
      }
    }
    for (i, name) in names.enumerate() {
      content((label-width - 0.3, y(i)), anchor: "east", text(weight: "bold", fill: navy)[#name])
      line((label-width, y(i)), (label-width + width, y(i)), stroke: 0.8pt + rule-blue)
    }
    if ticks != none {
      for t in ticks {
        line((x(t), bottom + 0.15), (x(t), bottom - 0.05), stroke: 0.5pt + muted)
        content((x(t), bottom - 0.35), text(size: 0.8em, fill: muted)[#t#if unit != none { unit }])
      }
    }
    for item in items {
      if item.kind == "bar" {
        let color = if item.hot { orange } else { blue }
        rect((x(item.from), y(item.lane) + 0.13), (x(item.to), y(item.lane) - 0.13),
          fill: if item.hot { pale-orange } else { pale-blue }, stroke: 0.8pt + color, radius: 0.06)
        if item.label != none {
          // 帯の名前は左端にそろえる。中央に置くと、帯の上を横切る矢印のラベルと重なりやすい。
          content((x(item.from) + 0.1, y(item.lane) + 0.42), anchor: "west",
            text(size: 0.9em, fill: if item.hot { orange-on-pale } else { blue })[#item.label])
        }
      } else if item.kind == "msg" {
        let (la, ta) = item.from
        let (lb, tb) = item.to
        let color = if item.hot { orange } else { navy }
        line((x(ta), y(la)), (x(tb), y(lb)), stroke: 1.1pt + color, mark: (end: ">", fill: color, scale: 0.8))
        if item.label != none {
          // ラベルは線の中点の右に置き、線と重ならない側 (下向きの矢印なら上、上向きなら下) へ伸ばす。
          content(((x(ta) + x(tb)) / 2 + 0.2, (y(la) + y(lb)) / 2), anchor: if lb > la { "south-west" } else { "north-west" },
            text(size: 0.9em, fill: if item.hot { orange-on-pale } else { ink })[#item.label])
        }
      } else if item.kind == "mark" {
        let color = if item.hot { orange } else { navy }
        let (px, py) = (x(item.at), y(item.lane))
        if item.symbol == "cross" {
          line((px - 0.16, py - 0.16), (px + 0.16, py + 0.16), stroke: 2pt + color)
          line((px - 0.16, py + 0.16), (px + 0.16, py - 0.16), stroke: 2pt + color)
        } else if item.symbol == "ok" {
          circle((px, py), radius: 0.15, fill: white, stroke: 1.2pt + color)
        } else if item.symbol == "ng" {
          circle((px, py), radius: 0.15, fill: color, stroke: none)
        } else {
          circle((px, py), radius: 0.09, fill: color, stroke: none)
        }
        if item.label != none {
          content((px, if item.side == "above" { py + 0.45 } else { py - 0.45 }), text(size: 0.9em, fill: if item.hot { orange-on-pale } else { muted })[#item.label])
        }
      }
    }
  })
}
