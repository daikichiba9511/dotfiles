# Python で設定と処理を組み合わせる

Python では設定を値で渡し、計算は関数に書く。いくつかの設定を一組として扱うときは `dataclass` を使う。その値に固有の操作があるときは、同じ型にメソッドを持たせられる。

## 渡す値と寿命で関数・dataclass・class を選ぶ

しきい値を変えて予測を比べる実験なら、まず `predict(scores, threshold)` と書ける。呼び出しを一行読めば、今回どの値を変えたか分かる。窓幅や移動幅も含めて一組の条件として渡すようになったら、`dict` に詰めず `@dataclass(frozen=True)` で名前を付ける。計算は引き続き、その設定を引数に取る関数で書ける。

クラスを選ぶ目安は、作った値を誰がいつまで使うかにある。たとえば標準化では、訓練データから求めた平均と標準偏差を、検証時にも推論時にも使う。`scaler.transform(values)` と書けば、どの学習済み統計量で変換するのかが呼び出しに残る。Go や Rust の構造体にメソッドを添えるように、保持する値と、その値に固有の操作だけを一緒に置く。状態を持たない手順を寄せ集めただけのクラスや深い継承は作らない。

```python
from dataclasses import dataclass


@dataclass(frozen=True)
class WindowConfig:
    size: int
    stride: int


def slice_windows(values: list[float], cfg: WindowConfig) -> list[list[float]]:
    windows: list[list[float]] = []
    for start in range(0, len(values) - cfg.size + 1, cfg.stride):
        windows.append(values[start : start + cfg.size])
    return windows


@dataclass(frozen=True)
class StandardScaler:
    mean: float
    std: float

    def transform(self, values: list[float]) -> list[float]:
        return [(v - self.mean) / self.std for v in values]
```

## クロージャに可変状態を隠さない

設定や履歴、試行ごとのカウンタをクロージャ（`nonlocal` や外側の `dict`・`list` への参照）に閉じ込めたくなったら、設計を見直す合図にする。クロージャの奥に書き換わる値があると、関数を呼び出す側から寿命や変更箇所が見えず、別の実験試行やリクエストへ前回の状態が持ち越されやすい。

一回で使い切る値なら引数で渡す。複数の処理にまたいで持ち越す値なら、作る場所と使う場所の両方から持ち主が分かる `dataclass` や `class` に切り出す。

## 呼び出しをまたいで残る値

関数へ渡した `list`、`dict`、`DataFrame` を内部で直接書き換えると、呼び出し元のデータや別の交差検証フォールドへ影響が漏れる。基本は新しい値を返し、メモリや速度の都合で破壊的更新を選ぶ実験処理では、`normalize_inplace` のように書き換えが伝わる名前にして戻り値を `None` にする。

既定引数に `items=[]` や `cache={}` のような可変オブジェクトを書くと、全呼び出しで同じ実体が共有される。既定値は `None` にして関数内で新しく作る。モジュール変数や `@lru_cache` がテストや試行をまたいで結果を変えるなら、グローバルに置かず引数やインスタンスの寿命に閉じ込める。

## 入力を読む境界の例外と既定値

Python の `json.JSONDecodeError` は `ValueError` のサブクラスなので、広い `except ValueError:` で複数の処理を囲むと、JSON の構文違反と別の変換エラーが混ざる。`try` は `json.loads` など、変換したい例外を起こす呼び出しだけに掛ける。また、`payload.get("user_id", "")` のように必須キーを既定値で受けると欠落が正常な空文字として後段へ流れる。`.get()` は仕様上省略できる項目に限り、必須項目は境界で検証するか `payload["user_id"]` で落とす。
