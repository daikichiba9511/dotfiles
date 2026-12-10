#import "@preview/polylux:0.4.0": slide, toolbox

// 深い青は構造 (表題の帯、表紙、主張の線)、薄い青は面 (図の箱、補足)、オレンジは意味の強調 (注目する段階、選んだ値) に使う。
#let navy = rgb("#1b3a6b")
#let blue = rgb("#2f62a8")
#let ink = rgb("#1f2d3d")
#let muted = rgb("#5b6b7f")
#let paper = rgb("#fbfcfe")
#let pale-blue = rgb("#e8f1fb")
#let rule-blue = rgb("#c5d5ea")
#let orange = rgb("#e07a1f")
#let pale-orange = rgb("#fdeedd")
// 小さな文字は背景とのコントラスト比 4.5 以上にするため、文字用のオレンジを背景ごとに分ける。
#let orange-on-pale = rgb("#a8520e")
#let orange-on-navy = rgb("#f4a259")

// metropolis-polylux の帯は本文の文字色で塗られるため、帯の色を本文と分けるには帯を作り直す。
#let title-header = toolbox.next-heading(h => {
  show: toolbox.full-width-block.with(fill: navy, inset: 1em)
  set align(horizon)
  set text(fill: white, size: 1.2em)
  strong(h)
})

#let apply-palette(body) = {
  set page(header: title-header, fill: paper)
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

#let lesson(title, body, quiet: false) = slide({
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

#let source-note(body) = block(width: 100%)[
  #v(5pt)
  #align(right, text(size: 8.5pt, fill: muted)[#body])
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
  quiet: false,
) = lesson(title, [
  #claim(point, quiet: quiet)
  #v(if quiet { 0.85em } else { 0.5em })
  #prose(
    explanation,
    quiet: quiet,
    width: if quiet and representation == none { 86% } else { 100% },
  )
  #if representation != none {
    v(if quiet { 0.5em } else { 0.65em })
    representation
  }
  #if note != none {
    v(0.55em)
    supplement(note)
  }
  #if source != none {
    source-note(source)
  }
], quiet: quiet)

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
