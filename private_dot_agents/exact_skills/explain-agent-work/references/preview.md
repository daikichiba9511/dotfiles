# SSH 先で生成した説明を手元で開く

この手順では、Bun と Rex サーバーが教材のあるホストで動く。手元の Rex クライアントはそのサーバーへ接続できるものとする。

教材のあるホストで `doc` と `skill` を絶対パスに設定し、教材のビルド後に実行する。Bun がログインシェルの PATH にない場合は、インストール済みの Bun の絶対パスを使う。

```sh
rex run --focus=false --shell=none --json -- "$(command -v bun)" "$skill/scripts/serve.ts" "$doc"
```

現在の Rex セッションに配信用のブロックができる。複数のセッションがあって SSH シェルの所属先が決まらない場合は、`rex run -s <session>` で対象を指定する。生成されたブロックの ID を使って、同じホストで `rex block capture -b <block-id> --trim` を実行する。表示された URL を `curl` で開くと、HTML が配信されているか確かめられる。

手元の端末で次を実行する。ホスト名には手元の `rex hosts` に登録した接続名を使う。

```sh
rex -S <host> forward open <block-id>
```

Rex がブロック内の Bun の待受ポートを検出し、手元の空きポートに転送してブラウザを開く。URL だけ欲しい場合は `--no-open` を付ける。転送はこのコマンドの実行中だけ使える。終了は手元で Ctrl-C、配信サーバーを止めるときは教材のホストで `rex block close <block-id>` を実行する。

Rex サーバーが手元にあり、そのブロックから通常の SSH で別のホストへ入っている場合、別ホスト上の Bun はブロックの待受ポートとして検出されない。その構成では、SSH 先で `bun "$skill/scripts/serve.ts" "$doc"` を実行する。手元で `ssh -N -L 127.0.0.1:<local-port>:127.0.0.1:<printed-port> <ssh-host>` を実行し、ブラウザで `http://127.0.0.1:<local-port>/` を開く。
