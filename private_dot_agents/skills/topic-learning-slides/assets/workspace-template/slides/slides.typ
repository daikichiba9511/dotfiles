#import "theme.typ": *

#show: setup-deck.with(
  plan: toml("../plan.toml"),
  sources: csv("../sources.csv", row-type: dictionary),
  claims: csv("../claims.csv", row-type: dictionary),
)

// 全体図を 1 つの関数で描き、focus で節ごとの注目箇所だけを切り替える。
// 解法の要約では assets/solution-map.typ を参考に、処理と工夫を一枚に描く。全体図にも claims を渡す。
// 処理を追うなら flow-strip、包含を示すなら zone を使う。roadmap は論点の順序を示す。
#let topic-map(focus: none) = roadmap(
  ([TODO: 論点 1], [TODO: 論点 2]),
  active: focus,
)

#title-slide(
  [TODO: トピック名],
  [TODO: この資料で答える中心の問い],
  [TODO: 読者・熟練度・調査範囲・取得日],
  id: "P-01",
)

#statement-slide(
  [TODO: 読了後に説明または判断できるようになる問いを 1 文で書く。],
  kicker: [この資料の問い],
  note: [TODO: 最初から最後まで使い回す通し具体例を 1 文で添える。],
  id: "P-02",
  role: "overview",
)

#explainer(
  [全体像と通し具体例],
  [TODO: 各論へ入る前に、全体の構成と論点同士の関係を示す。],
  [
    TODO: 通し具体例を入力・構造・出力の順で示し、論点間の関係（前提、代替、トレードオフ等）を文章でも書く。
  ],
  id: "P-03",
  role: "overview",
  representation: topic-map(),
)

#section-slide(
  [01],
  [TODO: 論点 1 の名前],
  [TODO: この節で答える問いを 1 文で書く。],
  figure: topic-map(focus: 0),
  id: "P-04",
)

#explainer(
  [TODO: 論点 1 の仕組み],
  [TODO: 読者に持ち帰ってほしい主張を 1 文で書く。],
  [
    TODO: 通し具体例を使い、前提・操作・条件・帰結を自然な日本語で説明する。
  ],
  id: "P-05",
  claims: ("C-001",),
  // 図解するときは quiet を外し、representation に図を渡す。上の本文に図のどこを見て、なぜそう判断できるかを書く。
  quiet: true,
)

#question-slide(
  [TODO: 条件を変えたときの確認],
  [TODO: 通し具体例の条件を 1 箇所だけ変えた状況を書く。],
  [TODO: 帰結の予測、成立境界、または判断手順を問う 1 文を書く。],
  id: "P-06",
)

#answer-slide(
  [TODO: 条件変更の帰結と判断根拠],
  [TODO: 帰結を 1 文で言い切る。],
  [
    TODO: どの仕組み・式の項・制約によってその帰結になるかを説明する。
  ],
  id: "P-07",
  for-id: "P-06",
  claims: ("C-001",),
)

#set-section([まとめ])

#explainer(
  [この資料で分かったことと限界],
  [TODO: 冒頭の問いに対する結論と、判断できる範囲をまとめる。],
  [],
  id: "P-08",
  role: "summary",
  representation: recap((
    [TODO: 論点 1 の結論。],
    [TODO: この結論が成り立つ範囲と未確認事項。],
  )),
)

#set-section([出典])

#sources-slide(id: "P-09")
