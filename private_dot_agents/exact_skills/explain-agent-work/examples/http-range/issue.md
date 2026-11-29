# 動画の途中へ飛ぶとき、HTTP は何バイト返すのか

<!-- theme: blue-paper -->

動画プレーヤーで再生位置を後ろへ動かすと、まだ読み込んでいない場所から再生が始まることがある。プレーヤーが必要なバイト位置を把握できているとき、HTTP は一つのファイルの一部だけを要求できる。この仕組みを、長さ16バイトの「動画」に置き換えて追ってみよう。実際に動画をデコードする処理は扱わない。ここで確かめたいのは、**同じファイルのどこを切り出し、その切片を受信側がどう配置できるか**である。

## 再生時刻とバイト位置の間にあるもの

画面で指定する「30秒」と、サーバーが返す「先頭から何バイト目」は異なる座標である。時刻から必要なデータ位置を決めるのはプレーヤーとメディア形式の役目である。可変ビットレートやフレーム間の依存があれば、ファイル長に再生時間の割合を掛けても必要な範囲は決まらない。HTTP の Range は、クライアントが決めた位置を**選択された表現のバイト列**上でやり取りする。

例では `/clip` のバイト列を `0123456789ABCDEF` に固定する。全て ASCII で、各文字がちょうど1バイトに対応する。日本語テキストを UTF-8 で返す場合、文字数とバイト数は一般に一致しない。圧縮による違いも避けるため、このサーバーは Content-Encoding を使わず、同じ16バイトを毎回選ぶ。[RFC 9110 `14.1.2](https://www.rfc-editor.org/rfc/rfc9110.html#section-14.1.2)

<!-- include: layers.html -->

## 4 から 9 までには、6バイトある

`Range: bytes=4-9` は、先頭をオフセット0としたときの位置4から位置9までを**両端を含めて**指定する。この要求に対応する本文は `456789` である。プログラムで使う `subarray(start, stop)` は終端を含まないので、読み替えた区間は `[4, 10)` になる。ここで最も起きやすい失敗は、HTTP の終端の値をそのまま配列の終端に渡し、最後の1バイトを落とすことである。

<!-- part: offsets -->

<!-- part: offsets-equations -->

応答の `Content-Length: 6` は、今回送る本文の長さを伝える。一方、`Content-Range: bytes 4-9/16` の最後の16は、元の表現全体の長さである。クライアントはこのヘッダーから、「受け取る6バイトを全体のどこに置くか」を知る。ステータス `206 Partial Content` と切片の位置と本文の長さが互いに整合する必要がある。[RFC 9110 `14.4](https://www.rfc-editor.org/rfc/rfc9110.html#section-14.4)・[`15.3.7](https://www.rfc-editor.org/rfc/rfc9110.html#section-15.3.7)

## サーバーは要求を三通りに扱う

通常の GET には全体を `200 OK` で返す。サーバーが範囲をサポートし、要求された単一区間と表現に重なりがあるなら、この例では `206` と切片を返す。開始が16なら、存在する最後のオフセット15を越えている。形式は正しいが取り出せる部分がなく、`416 Range Not Satisfiable` と `Content-Range: bytes */16` を返す。

一方、`bytes=14-99` は開始位置14に重なりがある。終端を15に丸めれば `EF` を返せる。終端を越えたという事実だけで416にすると、この正当な要求を拒んでしまう。`bytes=9-4` は終端が開始より小さい不正な指定である。以下の小さなサーバーは不正な書式と未対応の形式を無視して通常の200を返す。規格上、サーバーは Range 自体を無視できるため、クライアントは Range を送っただけで206を前提にできない。[RFC 9110 `14.2](https://www.rfc-editor.org/rfc/rfc9110.html#section-14.2)・[`15.5.17](https://www.rfc-editor.org/rfc/rfc9110.html#section-15.5.17)

<!-- include: branches.html -->

## 境界の判定をコードにする

次の二つの TypeScript ブロックを順に `server.ts` に保存する。最初のブロックはネットワークから独立した関数である。返す値を `full`、`none`、`part` に分け、区間があるときは**すでに終端を除いた** `stop` を渡す。HTTP の両端を含む表現との変換をこの関数に集めると、本文を切り出す側でプラス1を重ねずに済む。

```ts
type Selection =
  | { kind: "full" | "none" }
  | { kind: "part"; start: number; stop: number };

function selectRange(header: string | undefined, length: number): Selection {
  const match = /^bytes=(\d*)-(\d*)$/i.exec(header ?? "");
  if (!match || (!match[1] && !match[2])) return { kind: "full" };

  const [, first, last] = match;
  const n = BigInt(length); // この教材の表現は空でない
  if (!first) {
    const count = BigInt(last);
    if (count === 0n) return { kind: "none" };
    const start = count >= n ? 0n : n - count;
    return { kind: "part", start: Number(start), stop: length };
  }
  const start = BigInt(first);
  const end = last ? BigInt(last) : n - 1n;
  if (last && end < start) return { kind: "full" };
  if (start >= n) return { kind: "none" };
  const stop = end >= n ? n : end + 1n;
  return { kind: "part", start: Number(start), stop: Number(stop) };
}
```

`bytes=12-` は末尾まで、`bytes=-4` は末尾の4バイトを表す。今回の表現では両方とも `CDEF` になる。ファイルが長くなれば二つの意味は分かれる。数値をいったん `BigInt` で読むのは、ヘッダーに書かれた桁の多い整数を丸める前に比較するためである。実データの範囲へ収めてから配列の添字に変換する。

### 判定を HTTP 応答に接続する

次のブロックは Bun 上で `node:http` を使う。GET と HEAD のみを受け付け、HEAD では通常の全体 GET と同じ長さを示して本文を送らない。複数区間や条件付きの `If-Range` はこの教材では実装せず、該当する GET には表現全体を返す。サンプルのポートは OS に選ばせ、接続先を起動時に表示する。

```ts
import { createServer } from "node:http";

const data = Buffer.from("0123456789ABCDEF", "ascii");
const server = createServer((req, res) => {
  if (req.url !== "/clip") {
    res.writeHead(404).end();
    return;
  }
  if (req.method !== "GET" && req.method !== "HEAD") {
    res.writeHead(405, { Allow: "GET, HEAD" }).end();
    return;
  }

  res.setHeader("Accept-Ranges", "bytes");
  res.setHeader("Content-Type", "application/octet-stream");
  const header = req.method === "GET" && req.headers["if-range"] === undefined
    ? req.headers.range : undefined;
  const range = selectRange(header, data.length);
  if (range.kind === "part") {
    const { start, stop } = range;
    res.setHeader("Content-Range", `bytes ${start}-${stop - 1}/${data.length}`);
    res.writeHead(206, { "Content-Length": stop - start });
    res.end(data.subarray(start, stop));
  } else if (range.kind === "none") {
    res.setHeader("Content-Range", `bytes */${data.length}`);
    res.writeHead(416, { "Content-Length": 0 }).end();
  } else {
    res.writeHead(200, { "Content-Length": data.length });
    res.end(req.method === "HEAD" ? undefined : data);
  }
});
server.listen(0, "127.0.0.1", () => {
  const address = server.address();
  if (address && typeof address !== "string") {
    console.log(`http://127.0.0.1:${address.port}/clip`);
  }
});
```

## ヘッダーと本文の両方を観測する

一つの端末で `bun server.ts` を実行する。別の端末で、表示された URL を変数 `URL` に設定して次を実行する。`-i` を付けるとステータス、ヘッダー、空行、本文を続けて読める。

```sh
curl -si "$URL"
curl -si -H 'Range: bytes=4-9' "$URL"
curl -si -H 'Range: bytes=14-99' "$URL"
curl -si -H 'Range: bytes=16-' "$URL"
```

| 要求 | ステータス | Content-Range | Content-Length | 本文 |
| --- | --- | --- | --- | --- |
| 通常の GET | 200 | なし | 16 | 0123456789ABCDEF |
| bytes=4-9 | 206 | bytes 4-9/16 | 6 | 456789 |
| bytes=14-99 | 206 | bytes 14-15/16 | 2 | EF |
| bytes=16- | 416 | bytes */16 | 0 | 空 |

上の表は掲載したサーバーにリクエストを送り、実際に受け取った結果である。正常な206しか試さないと、末尾の丸めや416の全長表示は確かめられない。下の選択では、同じ最終バイトに対して開始点を一つずつ進める。結果を選ぶ前に、取得できるバイト数を予測してみよう。

<!-- part: probe -->

## 分割した切片をつなぐときの条件

前半の8バイトを受け取った後でサーバー上のファイルが更新されると、後半の8バイトが別の版に由来する可能性がある。どちらの応答も正しい206なのに、つないだ全体が壊れる。バイト位置が一致することに加え、同じ表現の版に属することが必要である。

実サービスが強い ETag を返す場合、クライアントは以前の ETag を `If-Range` に入れて、続きの取得を要求できる。検証子が一致しなくなった場合、サーバーはその Range を無視する。全体の200が返ったら、古い切片に追記せず全体を置き換える。先ほどの小さいサーバーが条件付き要求で保守的に200を返した理由もここにある。[RFC 9110 `13.1.5「If-Range」](https://www.rfc-editor.org/rfc/rfc9110.html#section-13.1.5)

## 理解を確かめる

<!-- part: check -->
