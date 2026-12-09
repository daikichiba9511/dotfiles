# コードの書き方

コードを書く、直す、レビューするときの基準は、nnc-mode にだけ書く。ここには書かない (2 か所に書くと食い違うため)。

- 設計、失敗の扱い、コメントと制約の置き場所: `~/.agents/skills/nnc-mode/principles/engineering.md`
- 言語ごとの指針: `~/.agents/skills/nnc-mode/languages/` (Python、TypeScript)
- インフラの定義 (CDK、Terraform): `~/.agents/skills/nnc-mode/principles/infrastructure-code.md`
- テスト: `~/.agents/skills/nnc-mode/principles/behavior-tests.md`

nnc-mode を起動していないときも、コードを書く前に該当するファイルを読む。

同じ案内を Codex の `~/.codex/AGENTS.md` の「Coding Standards」にも書いている。ファイルの場所を変えるときは両方を直す。
