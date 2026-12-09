# インフラの定義を宣言的に書く

CDK、Terraform などでインフラの定義を書くときと、そのレビューで使う。CDK は汎用言語なのでロジックを書けるが、書かずに宣言的に保つ。

## なぜ宣言的に書くか

Terraform や Kubernetes のような宣言的な道具は、手順ではなく最後の状態を書かせる。最後の状態が書いてあるので、適用の前に差分 (plan、diff) を読んで判断できる。

設定にロジックを入れると、設定は少しずつ言語になり、実行しないと意味が分からなくなる。Google は Borg の設定言語がチューリング完全になり、読み解けなくなったと振り返っている。Kubernetes はその反省から、設定をデータとして扱う。

Nix、CUE、Dhall、Starlark は、ロジックを全部は禁じていない。守っているのは、同じ入力から必ず同じ結果が出ること、隠れた状態が無いこと、結果を実行前に読めることである。インフラの定義でロジックを書かないのは、これを守るいちばん確かな方法だからである。

## 書き方

1. **スタックのコードは全環境で 1 つにし、中で環境によって分岐しない。** `if (env === "prod")` のような分岐を書かない。stg で確かめた定義が、そのまま prod に行くようにするためである。
2. **環境ごとの違いは、環境ごとの設定ファイルに、計算しないデータとして書く。** 値が同じでも、環境ごとに全部書く。共通の値をまとめる層、継承、既定値の上書きを作らない。重複はここに集め、愚直に宣言する。
3. **synth (plan) の中で入力を加工しない。** ファイルを探して読み込み検証する処理、ハッシュの計算、ネットワークの参照、時刻、アプリの最上位以外での環境変数の参照を書かない。外から来る値 (版の一覧など) は、データとして設定ファイルにそのまま入れる。値の形は、その値を書く段と読む段が確かめ、インフラの定義では確かめない。CDK の lookup の結果は `cdk.context.json` にコミットして固定する。
4. **自作の construct、モジュール、関数で包む層を作らない。** 1 回しか使わないリソースは、スタックの中に直接書く。公式の L2 construct と、公式のモジュールは使ってよい。Terraform では自作のモジュールを作らない。
5. **繰り返しは、設定のデータの要素を 1 対 1 で写すときだけ使う。** 条件で作る、作らないを切り替えたり、要素から別の値を計算したりしない。要素の追加と削除で、ほかのリソースの論理 ID やアドレスが変わらない形にする (CDK は要素のキーを ID に使い、Terraform は `count` ではなく `for_each` を使う)。

ロジックを書かなければ、テストするのは synth の結果が守る制約 (権限の範囲、受け付ける経路、論理 ID など) だけになる。ロジックを確かめるテストが要ると感じたら、先にそのロジックを消せないかを考える。制約のテストの書き方は [インフラの変更](../playbooks/infrastructure.md) の 4 章に従う。

## 全体像は図で補う

コードは何をどう作るかを正確に書けるが、全体がどう繋がるかを一目で見せるのは苦手である。そのため、構成の図を 1 枚、README に Mermaid で書く。

- 粒度は、リクエストの経路、起動や同期の流れ、どこから何を読み書きするかが分かる程度にする。リソースを全部は描かない。構成そのものを変えたときだけ図が変わる粒度にすれば、図は古くなりにくい。
- draw.io より Mermaid にするのは、文字なので PR の差分でコードと一緒にレビューでき、GitHub がそのまま図として表示するからである。
- 構成を変える PR では、図も一緒に直す。
- リソース単位の細かい確認が要るときは、synth のテンプレートか、テンプレートから生成した図を見る。生成した図はリポジトリに置かない。

## レビューで見ること

- 環境の名前で分岐していないか。
- 環境ごとの設定に、計算や参照で作った値が無いか。
- synth の中で、ファイルの読み込み、検証、変換、ハッシュ、ネットワーク、時刻を使っていないか。
- 自作の construct、モジュール、1 回しか呼ばない関数で、リソースの定義を包んでいないか。
- ループがデータの要素を 1 対 1 で写す以上のことをしていないか。
- 構成を変えたのに、README の構成の図が直っていないことはないか。

## 出典

- [Terraform の入門](https://developer.hashicorp.com/terraform/intro)。設定は最後の状態を書き、変更の前に plan を作る。
- [Terraform のモジュールの作り方](https://developer.hashicorp.com/terraform/language/modules/develop)。モジュールの使いすぎと薄いラッパーを勧めず、入れ子を浅く保つ。
- [AWS Prescriptive Guidance の Terraform の構成](https://docs.aws.amazon.com/prescriptive-guidance/latest/terraform-aws-provider-best-practices/structure.html)。単一リソースを包むのは、概念を足さずに層を足すだけである。
- [AWS CDK のベストプラクティス](https://docs.aws.amazon.com/cdk/v2/guide/best-practices.html)。同じ環境なら同じ結果になること、construct の中で環境変数を読まないこと、`cdk.context.json` をコミットすること。
- [Borg, Omega, and Kubernetes (2016)](https://queue.acm.org/detail.cfm?id=2898444)。設定言語がチューリング完全になり、読み解けない「configuration is code」になった。
- [Kubernetes の宣言的な管理の設計文書](https://github.com/kubernetes/design-proposals-archive/blob/main/architecture/declarative-application-management.md)。設定はデータとして扱い、コードに変えない。
- [The Configuration Complexity Clock (2012)](https://mikehadlow.blogspot.com/2012/05/configuration-complexity-clock.html)。設定を複雑にしていくと、最後は劣った言語でのハードコードに戻る。
- [The Rule of Least Power](https://www.w3.org/DesignIssues/Principles.html)。弱い言語ほど、書いたデータでできることが増える。
- [Kief Morris の環境の管理の記事](https://www.thoughtworks.com/en-ec/insights/blog/using-pipelines-manage-environments-infrastructure-code-0)。同じコードを全環境で動かし、違いは設定に分ける。
