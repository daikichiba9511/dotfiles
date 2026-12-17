#import "@preview/polylux:0.4.0": slide, toolbox
#import "@preview/metropolis-polylux:0.1.0" as metropolis
#import "@preview/cetz:0.3.4"

// ネイビー (navy、blue) は構造 (表紙、節の扉、見出し)、オレンジは意味の強調 (注目する段階、選んだ値) に使う。
// 面の塗りは強調する所 (pale-orange) に限る。表紙と節の扉も白地にし、ほかの箱は白地に細い線で描く。
#let navy = rgb("#1b4a8c")
#let blue = rgb("#2f6db5")
#let ink = rgb("#18212e")
#let body-ink = rgb("#2c3644")
#let muted = rgb("#57636f")
#let faint = rgb("#a8b1bd")
#let paper = rgb("#fbfcfd")
#let pale-blue = rgb("#e9eff6")
#let rule-blue = rgb("#c2cfdf")
#let border-blue = rgb("#9fb1c8")
#let orange = rgb("#e07a1f")
#let pale-orange = rgb("#fdeedd")
// 薄い面の上の小さなオレンジ文字はコントラスト比 4.5 以上を保つため濃い色を使う。
#let orange-on-pale = rgb("#a8520e")

// 現在の節名と、setup-deck が読み込んだ設計・出典・主張データ。
#let section-state = state("lesson-section", none)
#let deck-data = state("deck-data", (plan: none, sources: (), claims: ()))
#let set-section(label) = section-state.update(label)

// 図や枠の見せ方。全体図を節ごとに再掲して扱う部分だけを強調するときにも使う。
#let tone(state) = if state == "focus" {
  (fill: pale-orange, stroke: 1pt + orange, text: ink, label: orange-on-pale)
} else if state == "fade" {
  (fill: paper, stroke: 0.5pt + rule-blue, text: faint, label: faint)
} else {
  (fill: white, stroke: 0.8pt + border-blue, text: ink, label: blue)
}

#let _split-ids(value) = value.split(";").map(s => s.trim()).filter(s => s != "")

#let _source-ids-for-claims(data, claim-ids) = {
  let by-id = (:)
  for row in data.claims {
    by-id.insert(row.at("claim_id", default: ""), row)
  }
  let out = ()
  for cid in claim-ids {
    if cid in by-id {
      for sid in _split-ids(by-id.at(cid).at("source_ids", default: "")) {
        if sid not in out { out.push(sid) }
      }
    }
  }
  out
}

#let _emit-slide-meta(ev, id, role: none, claims: (), for-id: none) = {
  if id != none {
    context [#metadata((
      ev: ev,
      id: id,
      role: role,
      claims: claims,
      for_id: for-id,
      page: here().page(),
    )) <deck-slide>]
  }
}

// 見出しは「節の名前」と「スライドの表題」を小さく 1 行に置く。主張 (claim) を本文で最も大きな文字にする。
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

// デッキ全体の書式とデータを一度に設定する。
// metropolis-polylux は strong の太さを 100 しか上げず BIZ UDPGothic で太字にならないため delta: 300 に戻す。
#let setup-deck(
  plan: none,
  sources: (),
  claims: (),
  deck: none,
  text-font: "BIZ UDPGothic",
  math-font: "New Computer Modern Math",
  code-font: "HackGen35 Console NF",
  body,
) = {
  let deck-title = if deck != none {
    deck
  } else if plan != none and "meta" in plan and "topic" in plan.meta {
    plan.meta.topic
  } else {
    none
  }
  show: metropolis.setup.with(
    text-font: text-font,
    math-font: math-font,
    code-font: code-font,
    text-size: 17pt,
  )
  set page(
    header: title-header,
    footer: context {
      set text(size: 9pt, fill: muted)
      if deck-title != none { deck-title }
      h(1fr)
      [#counter(page).get().first() / #counter(page).final().first()]
    },
    fill: paper,
    margin: (top: 3.4em, bottom: 2.6em, x: 2.2em),
    header-ascent: 30%,
    footer-descent: 40%,
  )
  set text(lang: "ja", fill: ink)
  set par(leading: 0.66em)
  set list(spacing: 0.38em)
  set strong(delta: 300)
  show emph: it => text(fill: orange, it.body)
  deck-data.update((plan: plan, sources: sources, claims: claims))
  body
}

// 出典は本文から離し、スライドの下端に固定する。claims から自動解決した ID も並べる。
#let source-strip(body, claims: ()) = context {
  let auto-ids = _source-ids-for-claims(deck-data.get(), claims)
  if body != none or auto-ids.len() > 0 {
    block(width: 100%, inset: (top: 6pt))[
      #text(size: 8.5pt, weight: "bold", fill: blue)[出典]
      #h(0.6em)
      #if body != none {
        text(size: 8.5pt, fill: muted)[#body]
        if auto-ids.len() > 0 { h(0.4em) }
      }
      #if auto-ids.len() > 0 {
        text(size: 8.5pt, fill: muted)[#auto-ids.map(id => "[" + id + "]").join(" ")]
      }
    ]
  }
}

#let source-mark(id) = [
  #metadata((id: id)) <deck-source>
  #text(size: 8.5pt, fill: muted)[[#id]]
]

#let source-entry(id, title, location, inspected, retrieved, limitation) = block(
  width: 100%,
  inset: (y: 3.5pt),
  [
    #text(size: 9.8pt, weight: "bold", fill: navy)[[#id] #title]
    #linebreak()
    #text(size: 8.3pt, fill: muted)[#location · 確認範囲: #inspected · 取得日: #retrieved]
    #if limitation != none and limitation != "" {
      linebreak()
      text(size: 8.3pt, fill: muted)[制約: #limitation]
    }
  ],
)

// 本文・見出し・補足の共通部品。
#let claim(body, quiet: false) = block(width: if quiet { 90% } else { 100% })[
  #text(size: if quiet { 21pt } else { 22pt }, weight: "bold", fill: navy)[#body]
]

#let prose(body, quiet: false, width: 100%) = block(width: width)[
  #set text(size: if quiet { 16pt } else { 15pt }, fill: if quiet { ink } else { body-ink })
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

#let _kicker-badge(label) = [
  #box(width: 22pt, height: 3pt, fill: orange, baseline: -3pt)
  #h(7pt)
  #text(size: 11pt, weight: "bold", fill: orange-on-pale)[#label]
]

// --- スライド枠の公開関数 ---

#let title-slide(title, question, meta, id: none) = slide[
  #set page(header: none, footer: none, margin: (x: 3.2em, y: 2.6em), fill: paper)
  #_emit-slide-meta("start", id, role: "title")
  #set align(left + horizon)
  #box(width: 36pt, height: 4pt, fill: orange)
  #v(1.1em)
  #text(size: 32pt, weight: "bold", fill: navy)[#title]
  #v(0.5em)
  #text(size: 16pt, fill: muted)[#question]
  #place(bottom + left, text(size: 10pt, fill: muted)[#meta])
  #_emit-slide-meta("end", id, role: "title")
]

#let statement-slide(body, kicker: none, note: none, id: none, role: "overview", claims: ()) = slide[
  #set page(header: none, footer: none, margin: (x: 4em, y: 3em), fill: paper)
  #_emit-slide-meta("start", id, role: role, claims: claims)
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
  #_emit-slide-meta("end", id, role: role)
]

#let section-slide(number, name, question, figure: none, id: none) = slide[
  #set page(header: none, footer: none, margin: 0pt, fill: paper)
  #set-section([#number #name])
  #_emit-slide-meta("start", id, role: "section")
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
  #_emit-slide-meta("end", id, role: "section")
]

#let lesson(title, body, id: none, role: "explain", claims: (), for-id: none, source: none, quiet: false) = slide({
  set align(top)
  heading(level: 1, title)
  _emit-slide-meta("start", id, role: role, claims: claims, for-id: for-id)
  v(if quiet { 0.4fr } else { 0.9em })
  body
  v(if quiet { 0.6fr } else { 1fr })
  source-strip(source, claims: claims)
  _emit-slide-meta("end", id, role: role)
})

#let explainer(
  title,
  point,
  explanation,
  id: none,
  role: "explain",
  claims: (),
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
], id: id, role: role, claims: claims, source: source, quiet: quiet)

// 理解確認の問い (静的 2 ページ分離の前半)。答えを先出ししない。
#let question-slide(title, scenario, prompt, id: none, focus: none, note: none) = lesson(title, [
  #_kicker-badge[理解の確認]
  #v(0.45em)
  #claim(prompt, quiet: true)
  #v(0.8em)
  #block(width: 100%, inset: 12pt, radius: 4pt, fill: white, stroke: 0.7pt + rule-blue)[
    #text(size: 10.5pt, weight: "bold", fill: blue)[条件・状況]
    #v(4pt)
    #text(size: 15pt, fill: ink)[#scenario]
  ]
  #if focus != none {
    v(0.9fr)
    align(center, block({
      set align(left)
      focus
    }))
    v(0.6fr)
  }
  #if note != none {
    v(0.55em)
    supplement(note)
  }
], id: id, role: "question", quiet: focus == none)

// 理解確認の解答 (静的 2 ページ分離の後半)。for-id で直前の question-slide と結ぶ。
#let answer-slide(
  title,
  conclusion,
  explanation,
  id: none,
  for-id: none,
  claims: (),
  representation: none,
  note: none,
  source: none,
) = lesson(title, [
  #_kicker-badge[帰結と判断の根拠]
  #v(0.45em)
  #claim(conclusion, quiet: representation == none)
  #v(0.55em)
  #if explanation != [] {
    prose(explanation, quiet: representation == none)
  }
  #if representation != none {
    v(0.8fr)
    align(center, block({
      set align(left)
      representation
    }))
    v(0.8fr)
  }
  #if note != none {
    v(0.55em)
    supplement(note)
  }
], id: id, role: "answer", claims: claims, for-id: for-id, source: source, quiet: representation == none)

// 実際に参照された出典を sources.csv から初出順で自動描画する。多数時は slice: (開始, 終了) で分割できる。
#let sources-slide(id: none, title: [出典一覧], intro: none, slice: none) = lesson(title, context {
  let data = deck-data.get()
  let used = ()
  for elem in query(<deck-slide>) {
    let val = elem.value
    if val.ev == "start" {
      for sid in _source-ids-for-claims(data, val.claims) {
        if sid not in used { used.push(sid) }
      }
    }
  }
  for elem in query(<deck-source>) {
    let sid = elem.value.id
    if sid not in used { used.push(sid) }
  }
  let by-id = (:)
  for row in data.sources {
    by-id.insert(row.at("source_id", default: ""), row)
  }
  let subset = if slice != none {
    let (a, b) = slice
    let hi = calc.min(b, used.len())
    if a < hi { used.slice(a, hi) } else { () }
  } else {
    used
  }
  [#metadata((id: id, rendered: subset)) <deck-sources-rendered>]
  if intro != none {
    prose(intro, quiet: true)
    v(0.4em)
  }
  if subset.len() == 0 {
    text(size: 13pt, fill: muted)[参照済みの出典はありません。]
  } else {
    for sid in subset {
      if sid in by-id {
        let row = by-id.at(sid)
        source-entry(
          sid,
          row.at("title", default: ""),
          row.at("url_or_path", default: ""),
          row.at("inspected_scope", default: ""),
          row.at("retrieved_at", default: ""),
          row.at("limitations", default: ""),
        )
      }
    }
  }
}, id: id, role: "sources", quiet: true)

// --- 関係別の視覚部品 ---

#let stage(title, body, active: false) = {
  let st = tone(if active { "focus" } else { "normal" })
  block(width: 100%, inset: (x: 10pt, y: 8pt), radius: 3pt, fill: st.fill, stroke: st.stroke)[
    #text(size: 11.5pt, weight: "bold", fill: if active { st.label } else { navy })[#title]
    #v(3pt)
    #text(size: 12.5pt, fill: st.text)[#body]
  ]
}

// 入れ子の配置図。外側の箱が境界や空間を表し、内側に別の zone や要素を入れられる。
#let zone(label, body, state: "normal", inset: 10pt) = {
  let st = tone(state)
  block(width: 100%, inset: inset, radius: 4pt, fill: st.fill, stroke: st.stroke)[
    #text(size: 12pt, weight: "bold", fill: st.label)[#label]
    #v(5pt)
    #body
  ]
}

// 白黒で見ても注目箇所が分かるように、枠の太さも変える。
#let _diagram-tone(active) = if active {
  tone("focus") + (stroke: 2pt + orange,)
} else {
  tone("normal") + (label: navy,)
}

// 箱は同じ幅と高さに揃え、間の矢印に操作を添える。
#let flow-strip(input, steps, focus: none) = {
  let node(i, body) = {
    let st = _diagram-tone(i == focus)
    grid.cell(fill: st.fill, stroke: st.stroke, inset: (x: 5pt, y: 9pt),
      text(size: 13pt, weight: "bold", fill: st.label, body))
  }
  let cells = (node(0, input),)
  for (i, step) in steps.enumerate() {
    cells.push(stack(dir: ttb, spacing: 5pt,
      text(size: 12pt, fill: muted, step.via),
      cetz.canvas({
        import cetz.draw: line
        line((0, 0), (1.6, 0), stroke: 1pt + navy, mark: (end: ">", fill: navy))
      }),
    ))
    cells.push(node(i + 1, step.output))
  }
  grid(columns: (1fr,) + (auto, 1fr) * steps.len(), column-gutter: 7pt,
    align: center + horizon, ..cells)
}

// 短い区間にも名前と値を付けられるように、ラベルは帯の外側に置く。
#let split-bar(left-part, right-part, unit: [], focus: none) = {
  let parts = (left-part, right-part)
  let labels = ()
  let bands = ()
  for (i, part) in parts.enumerate() {
    assert(part.count > 0, message: "帯を二分するには両方の区間に正の値が必要です。")
    let st = _diagram-tone(i == focus)
    labels.push(text(size: 13pt, weight: "bold", fill: st.label)[
      #part.label #part.count#unit
    ])
    bands.push(grid.cell(fill: st.fill, stroke: st.stroke)[])
  }
  stack(dir: ttb, spacing: 6pt,
    grid(columns: (1fr, 1fr), align: (left, right), ..labels),
    grid(columns: parts.map(part => part.count * 1fr), rows: 26pt, ..bands),
  )
}

#let roadmap(items, active: none) = {
  let cells = ()
  for (i, item) in items.enumerate() {
    if i > 0 { cells.push(align(center + horizon, text(size: 14pt, fill: muted)[→])) }
    let st = tone(if active == i { "focus" } else if active == none { "normal" } else { "fade" })
    cells.push(block(width: 100%, inset: (x: 8pt, y: 6pt), radius: 3pt, fill: st.fill, stroke: st.stroke,
      text(size: 12pt, weight: "bold", fill: if active == i { st.label } else if active == none { navy } else { muted })[#item],
    ))
  }
  let columns = (1fr,) + range(items.len() - 1).map(_ => (14pt, 1fr)).flatten()
  grid(columns: columns, gutter: 4pt, ..cells)
}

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

#let _styled-table(columns, inset: (x: 8pt, y: 6pt), fill-fn: (x, y) => none, ..cells) = {
  set text(size: 13pt)
  table(
    columns: columns,
    inset: inset,
    stroke: (x, y) => if y == 0 { (bottom: 1pt + navy) } else { (bottom: 0.5pt + rule-blue) },
    fill: fill-fn,
    ..cells,
  )
}

#let th(body) = text(size: 0.88em, weight: "bold", fill: muted)[#body]

#let data-table(columns, hot: (), ..cells) = _styled-table(
  columns,
  fill-fn: (x, y) => if (x, y) in hot { pale-orange } else { none },
  ..cells,
)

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
  _styled-table(
    columns + (auto,),
    inset: (x: 8pt, y: 7pt),
    fill-fn: (x, y) => if y in hit-rows { pale-orange } else { none },
    ..cells,
  )
}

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

// 数式の段階的な導出。各 step は (式, 理由) または (expr: 式, note: 理由, hot: bool)。
#let derivation(steps, size: 15.5pt) = {
  let rows = ()
  let hot-rows = ()
  for (i, step) in steps.enumerate() {
    let item = if type(step) == dictionary {
      step
    } else {
      (expr: step.at(0), note: step.at(1, default: none), hot: false)
    }
    let is-hot = item.at("hot", default: false)
    if is-hot { hot-rows.push(i) }
    rows += (
      text(size: size, fill: ink)[#item.expr],
      if item.note != none {
        text(size: 11.5pt, weight: if is-hot { "bold" } else { "regular" }, fill: if is-hot { orange-on-pale } else { muted })[← #item.note]
      } else { [] },
    )
  }
  table(
    columns: (auto, auto),
    align: (left + horizon, left + horizon),
    inset: (x: 10pt, y: 9pt),
    stroke: (x, y) => if y < steps.len() - 1 { (bottom: 0.5pt + rule-blue) } else { none },
    fill: (x, y) => if y in hot-rows { pale-orange } else { none },
    ..rows,
  )
}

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

#let lane-msg(from, to, label: none, hot: false) = (kind: "msg", from: from, to: to, label: label, hot: hot)
#let lane-bar(lane, from, to, label: none, hot: false) = (kind: "bar", lane: lane, from: from, to: to, label: label, hot: hot)
#let lane-mark(lane, at, symbol: "dot", label: none, side: "below", hot: false) = (kind: "mark", lane: lane, at: at, symbol: symbol, label: label, side: side, hot: hot)
#let lane-range(from, to, label: none) = (kind: "range", from: from, to: to, label: label)

#let lanes(names, span: (0, 60), ticks: none, unit: none, items: (), width: 22, gap: 1.6, label-width: 3.2, size: 12pt) = {
  let (t0, t1) = span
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
          content((x(item.from) + 0.1, y(item.lane) + 0.42), anchor: "west",
            text(size: 0.9em, fill: if item.hot { orange-on-pale } else { blue })[#item.label])
        }
      } else if item.kind == "msg" {
        let (la, ta) = item.from
        let (lb, tb) = item.to
        let color = if item.hot { orange } else { navy }
        line((x(ta), y(la)), (x(tb), y(lb)), stroke: 1.1pt + color, mark: (end: ">", fill: color, scale: 0.8))
        if item.label != none {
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
