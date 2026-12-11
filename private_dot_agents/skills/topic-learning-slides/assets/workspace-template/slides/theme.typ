#import "@preview/polylux:0.4.0": slide, toolbox
#import "@preview/cetz:0.3.4"

// ネイビー (navy、blue) は構造 (表紙、節の扉、見出し)、オレンジは意味の強調 (注目する段階、選んだ値) に使う。
// 面の塗りは、強調する所 (pale-orange) に限る。表紙と節の扉も白地にする。ほかの箱は白地に細い線で描き、塗りの面を増やさない。
#let navy = rgb("#1b4a8c")
#let blue = rgb("#2f6db5")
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

// いまの節の番号と名前。section-slide と set-section が更新し、各ページの見出しの上に出す。
#let section-state = state("lesson-section", none)
#let set-section(label) = section-state.update(label)

// 見出しは「節の名前」と「スライドの表題」を小さく 1 行に置く。主張 (claim) を本文のいちばん大きな文字にし、見出しと主張が張り合わないようにする。
#let title-header = toolbox.next-heading(heading-body => context {
  let section = section-state.get()
  set align(bottom)
  block(width: 100%, inset: (bottom: 7pt), stroke: (bottom: 0.6pt + rule-blue))[
    #box(width: 14pt, height: 3pt, fill: orange, baseline: -4pt)
    #h(8pt)
    #if section != none {
      text(size: 11pt, weight: "bold", fill: orange-on-pale)[#section]
      h(10pt)
    }
    #text(size: 13pt, weight: "bold", fill: navy)[#heading-body]
  ]
})

// deck は各ページの左下に出す資料名で、none なら出さない。
// metropolis-polylux の setup は strong の太さを 100 しか上げず、BIZ UDPGothic では太字にならないため、700 に戻す。
#let apply-palette(body, deck: none) = {
  set page(
    header: title-header,
    footer: context {
      set text(size: 9pt, fill: muted)
      if deck != none { deck }
      h(1fr)
      [#counter(page).get().first() / #counter(page).final().first()]
    },
    fill: paper,
    margin: (top: 3.4em, bottom: 2.6em, x: 2.2em),
    header-ascent: 30%,
    footer-descent: 40%,
  )
  set text(fill: ink)
  set strong(delta: 300)
  show emph: it => text(fill: orange, it.body)
  body
}

#let title-slide(title, question, meta) = slide[
  #set page(header: none, footer: none, margin: (x: 3.2em, y: 2.6em), fill: paper)
  #set align(left + horizon)
  #box(width: 36pt, height: 4pt, fill: orange)
  #v(1.1em)
  #text(size: 32pt, weight: "bold", fill: navy)[#title]
  #v(0.5em)
  #text(size: 16pt, fill: muted)[#question]
  #place(bottom + left, text(size: 10pt, fill: muted)[#meta])
]

// 出典は本文から離し、スライドの下端に置く。どのスライドでも同じ位置にあるので、読者は探さずに済む。
#let source-strip(body) = block(width: 100%, inset: (top: 6pt))[
  #text(size: 8.5pt, weight: "bold", fill: blue)[出典]
  #h(0.6em)
  #text(size: 8.5pt, fill: muted)[#body]
]

// 本文の上端に主張と説明を置き、図はその下の残りの高さの中央に置く。図が上に寄って下に空白が残るのを避ける。
#let lesson(title, body, quiet: false, source: none) = slide({
  set align(top)
  heading(level: 1, title)
  v(if quiet { 0.4fr } else { 0.9em })
  body
  v(if quiet { 0.6fr } else { 1fr })
  if source != none {
    source-strip(source)
  }
})

#let claim(body, quiet: false) = block(width: if quiet { 90% } else { 100% })[
  #text(size: if quiet { 21pt } else { 22pt }, weight: "bold", fill: navy)[#body]
]

#let prose(body, quiet: false, width: 100%) = block(width: width)[
  #set text(size: if quiet { 16pt } else { 15pt }, fill: if quiet { ink } else { rgb("#2c3644") })
  #set par(
    leading: if quiet { 0.86em } else { 0.76em },
    spacing: if quiet { 1.15em } else { 0.72em },
  )
  #body
]

#let supplement(body) = block(width: 100%, inset: (left: 10pt, y: 2pt), stroke: (left: 2pt + rule-blue))[
  #text(size: 9.5pt, weight: "bold", fill: blue)[補足]
  #h(0.7em)
  #text(size: 11pt, fill: muted)[#body]
]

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
  #v(if quiet { 0.85em } else { 0.45em })
  #if explanation != [] {
    prose(
      explanation,
      quiet: quiet,
      width: if quiet and representation == none { 86% } else { 100% },
    )
  }
  #if representation != none {
    v(1fr)
    // 図は中央に置くが、表やまとめの中身まで中央揃えにしないよう、内側で左揃えに戻す。
    align(center, block({
      set align(left)
      representation
    }))
    v(1fr)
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
  fill: if active { pale-orange } else { white },
  stroke: if active { 1pt + orange } else { 0.6pt + rule-blue },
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
      fill: if on { pale-orange } else { white },
      stroke: if on { 1pt + orange } else { 0.6pt + rule-blue },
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

// 節の扉。白地の左側に番号と節の名前を置き、細い縦線で区切って、右にその節で答える問いを 1 文で置く。
// 表紙と扉を青の面で塗ると、資料全体で青の面積が多くなり重く見えるため、白地にしている。
// figure には、全体図のうちこの節が扱う部分だけを強調したもの (focus) を渡す。
#let section-slide(number, name, question, figure: none) = slide[
  #set page(header: none, footer: none, margin: 0pt, fill: paper)
  #set-section([#number #name])
  #grid(
    columns: (28%, 1fr),
    rows: 100%,
    block(width: 100%, height: 100%, stroke: (right: 1pt + rule-blue), inset: (x: 1.6em, y: 2em))[
      #set align(left + horizon)
      #text(size: 11pt, weight: "bold", fill: muted)[SECTION]
      #v(-0.6em)
      #text(size: 60pt, weight: "bold", fill: blue)[#number]
      #v(-0.2em)
      #text(size: 20pt, weight: "bold", fill: navy)[#name]
    ],
    block(width: 100%, height: 100%, inset: (x: 2.2em, y: 2.4em))[
      #set align(left + horizon)
      #text(size: 11pt, weight: "bold", fill: orange-on-pale)[この節の問い]
      #v(0.3em)
      #text(size: 26pt, weight: "bold", fill: navy)[#question]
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
    box(width: 28pt, height: 3pt, fill: orange, baseline: -4pt)
    h(8pt)
    text(size: 12pt, weight: "bold", fill: orange-on-pale)[#kicker]
    v(0.9em)
  }
  #text(size: 32pt, weight: "bold", fill: navy)[#body]
  #if note != none {
    v(1em)
    text(size: 15pt, fill: muted)[#note]
  }
]

// 目次。items は (節の名前, その節で答える問い) の組の配列で、資料の最初の方に 1 回だけ置く。
// extra には、まとめや付録のように問いを持たない項目の名前を渡す。番号を付けず、控えめに並べる。
#let agenda(items, extra: ()) = {
  let rows = ()
  for (i, (name, question)) in items.enumerate() {
    rows += (
      text(size: 24pt, weight: "bold", fill: orange)[#(i + 1)],
      text(size: 17pt, weight: "bold", fill: navy)[#name],
      text(size: 14.5pt, fill: muted)[#question],
    )
  }
  for name in extra {
    rows += ([], text(size: 13pt, weight: "bold", fill: faint)[#name], [])
  }
  grid(
    columns: (52pt, auto, 1fr),
    align: (right + horizon, left + horizon, left + horizon),
    stroke: (x, y) => if y < items.len() { (bottom: 0.5pt + rule-blue) },
    inset: (x, y) => (y: 10pt, left: if x == 0 { 0pt } else { 16pt }),
    ..rows,
  )
}

// よくある誤解を名指しして、正しい理解に置き換える。誤解は消して見せ、残すのは正しい方だけにする。
#let myth-fact(myth, fact, myth-label: [よくある理解], fact-label: [実際の挙動]) = grid(
  columns: (1fr, 1fr),
  gutter: 14pt,
  block(width: 100%, height: 100%, inset: 12pt, radius: 4pt, stroke: 0.6pt + rule-blue)[
    #text(size: 10.5pt, weight: "bold", fill: muted)[#myth-label]
    #v(4pt)
    #text(size: 15pt, fill: muted)[#strike(stroke: 1.2pt + muted)[#myth]]
  ],
  block(width: 100%, height: 100%, inset: 12pt, radius: 4pt, fill: pale-orange, stroke: 1pt + orange)[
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
  (fill: paper, stroke: 0.5pt + rule-blue, text: faint, label: faint)
} else {
  (fill: white, stroke: 0.8pt + rgb("#9fb1c8"), text: ink, label: blue)
}

// 表。hot に (列, 行) の組を渡すと、そのセルを答えとして強調する。行 0 は見出しの行である。
#let data-table(columns, hot: (), ..cells) = {
  set text(size: 13pt)
  table(
    columns: columns,
    inset: (x: 8pt, y: 6pt),
    stroke: (x, y) => if y == 0 { (bottom: 1pt + navy) } else { (bottom: 0.5pt + rule-blue) },
    fill: (x, y) => if (x, y) in hot { pale-orange } else { none },
    ..cells,
  )
}
#let th(body) = text(size: 0.88em, weight: "bold", fill: muted)[#body]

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
    fill: (x, y) => if y in hit-rows { pale-orange } else { none },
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
