# TypeScript で値を変換する

TypeScript では入力を書き換えない関数と具体的な型を基本にしつつ、読みやすさや計算量が崩れる箇所では局所的なループや素直な分岐へ切り替える。

## readonly の浅さと、引数配列・局所コレクションの違い

集計や判定は、入力と戻り値の型を見れば仕事が分かる関数にする。たとえば注文の明細から合計を求めるなら、呼び出し側は同じ明細を画面表示にも使うかもしれない。引数を `readonly LineItem[]` と宣言すると、集計の途中で配列を `.sort()` や `.push()` で書き換える誤りをコンパイラが検出できる。

この型が防ぐのは、配列を通じた要素の追加・削除・差し替えだ。各要素が持つプロパティは、それぞれの型に従う。要素の中身も書き換えない約束にするなら、要素の型側にも `readonly` を付ける。

一方、関数の中で新しく作った配列や `Map` は、結果を返すまで外からは見えない。条件に合う要素を集めたり通貨ごとに集計したりするなら、ループでその局所変数に追加してよい。`reduce` のたびに `[...result, item]` や `{ ...acc, [k]: v }` を作ると、それまでの結果を何度もコピーする。外から見える不変性を保ったまま、一度の走査で書ける。

```ts
type LineItem = {
  readonly currency: string;
  readonly amount: number;
  readonly canceled: boolean;
};

function sumActiveByCurrency(items: readonly LineItem[]): Map<string, number> {
  const totals = new Map<string, number>();
  for (const item of items) {
    if (item.canceled) continue;
    totals.set(item.currency, (totals.get(item.currency) ?? 0) + item.amount);
  }
  return totals;
}
```

プロジェクトに既存の関数型ライブラリがないのに、独自の `Option` や `Either` 基盤を持ち込むと、型の変換を追う負担のほうが大きくなる。標準の配列操作と局所ループで素直に書ける範囲に留める。

## 契約に合う型を選ぶ

状態ごとに持つ値が異なる契約を、`{ ok?: boolean; order?: Order; reason?: string }` のような省略可能プロパティの寄せ集めで表すと、`ok: true` なのに `order` が欠ける不正な組み合わせが型を通ってしまう。呼び出し側が仕様として分岐する結果は、リテラル型で判別できるユニオンにすると、あり得ない状態を型で防げる。

```ts
type Order = {
  readonly id: string;
  readonly total: number;
};

type OrderParseResult =
  | { readonly ok: true; readonly order: Order }
  | { readonly ok: false; readonly reason: string };

function formatOrderSummary(result: OrderParseResult): string {
  if (!result.ok) return `受付不可: ${result.reason}`;
  return `注文 ${result.order.id}（${result.order.total}円）`;
}
```

ユニオンが活きるのは、入力不備や在庫不足のように呼び出し元が結果を見て分岐する場面だ。接続断に対する再試行を呼び出し元が担うなら、その層まで元の例外を伝えればよい。

## 実行時に消える型と class の使いどころ

TypeScript の型注釈はコンパイル後に消える。`JSON.parse` の結果、HTTP リクエスト本文、環境変数を `as Order` や `any` で受けると、壊れた入力が検証されないまま内部へ入る。外部から届く値は境界で `unknown` として受け、スキーマ検証や型ガードを通してから業務型へ渡す。`as` や `!` は型システムが追えない前提をどうしても補う箇所に限り、理由を残す。

引数だけで値を計算できる処理は、そのまま関数として公開する。クラスを選ぶのは、保持する値と、それを使う操作の関係を呼び出し側でも型として保ちたいときだ。たとえば接続先と認証情報を持つクライアントや、開閉を伴うリソースのハンドルにはクラスを使う理由がある。状態を持たないメソッドを並べただけのクラスや深い継承は作らない。
