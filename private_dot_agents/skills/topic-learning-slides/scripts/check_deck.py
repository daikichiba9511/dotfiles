# /// script
# requires-python = ">=3.12"
# ///
"""Validate plan/sources/claims, compile and render a topic-learning-slides deck, and verify Typst metadata."""

import argparse
import csv
import json
import os
import re
import subprocess
import sys
import tomllib
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from pathlib import Path

SOURCE_COLUMNS = ("source_id", "title", "url_or_path", "source_type", "inspected_scope", "limitations", "retrieved_at")
CLAIM_COLUMNS = ("claim_id", "proposition", "condition", "evidence_type", "source_ids", "limitations", "issue_id", "destination")

SOURCE_TYPES = ("official", "paper", "author-report", "reproduction", "secondary")
PRIMARY_SOURCE_TYPES = ("official", "paper", "author-report", "reproduction")
EVIDENCE_TYPES = ("directly-observed", "official", "author-reported", "reproduced", "inference", "unavailable")
DESTINATIONS = ("main", "detail", "excluded")
PROFICIENCIES = ("初心者", "玄人", "混在")
GOALS = ("キャッチアップ", "実務判断")
RELATION_KINDS = ("前提", "代替", "組み合わせ", "トレードオフ", "精緻化", "反例", "根拠", "順序")
PAGE_ROLES = ("title", "overview", "section", "explain", "question", "answer", "summary", "sources")
PAGE_PARTS = ("main", "detail")
REQUIRED_META_KEYS = ("topic", "core_question", "reader", "proficiency", "goal", "running_example", "scope_in", "scope_out", "as_of")

TODO_FILES = ("plan.toml", "sources.csv", "claims.csv", "slides/slides.typ")
SLIDES = "slides/slides.typ"
PDF = "slides/slides.pdf"
RENDERS = "reviews/renders"
CONTACT_COLUMNS = 4

# `(?<!:)` keeps `//` inside URLs from being treated as Typst line comments.
TYPST_COMMENT = re.compile(r"/\*.*?\*/|(?<!:)//[^\n]*", re.DOTALL)
ID_PATTERNS = {
    "source": re.compile(r"^S-\d+$"),
    "claim": re.compile(r"^C-\d+$"),
    "issue": re.compile(r"^I-\d+$"),
    "page": re.compile(r"^P-\d+$"),
}
FONT_WARNING = "unknown font family"
EVAL_EXPR = (
    "("
    "slides: query(<deck-slide>).map(it => it.value),"
    "marks: query(<deck-source>).map(it => it.value.id),"
    "sources_rendered: query(<deck-sources-rendered>).map(it => it.value)"
    ")"
)


@dataclass(frozen=True)
class RenderResult:
    errors: list[str]
    page_count: int


def split_ids(value: str) -> list[str]:
    return [item.strip() for item in value.split(";") if item.strip()]


def read_csv_table(path: Path, columns: tuple[str, ...]) -> tuple[list[dict[str, str]], list[str]]:
    if not path.is_file():
        return [], [f"{path.name}: ファイルが見つからない"]
    with path.open(newline="", encoding="utf-8") as handle:
        reader = csv.DictReader(handle)
        if tuple(reader.fieldnames or ()) != columns:
            return [], [f"{path.name}: ヘッダは {','.join(columns)} である必要がある"]
        rows: list[dict[str, str]] = []
        errors: list[str] = []
        for idx, row in enumerate(reader, start=2):
            if None in row or any(v is None for v in row.values()):
                errors.append(f"{path.name} 行 {idx}: 列数がヘッダと一致しない")
                continue
            rows.append({k: v.strip() for k, v in row.items()})
        return rows, errors


def read_plan(path: Path) -> tuple[dict, list[str]]:
    if not path.is_file():
        return {}, ["plan.toml: ファイルが見つからない"]
    try:
        return tomllib.loads(path.read_text(encoding="utf-8")), []
    except tomllib.TOMLDecodeError as exc:
        return {}, [f"plan.toml: TOML 構文エラー: {exc}"]


def find_todos(workspace: Path, plan_only: bool) -> list[str]:
    errors: list[str] = []
    targets = TODO_FILES[:-1] if plan_only else TODO_FILES
    for relative in targets:
        path = workspace / relative
        if not path.is_file():
            continue
        text = path.read_text(encoding="utf-8")
        if relative.endswith(".typ"):
            text = TYPST_COMMENT.sub("", text)
        count = text.count("TODO")
        if count:
            errors.append(f"{relative}: TODO が {count} 個残っている")
    return errors


def check_unique_ids(items: Sequence[str], kind: str, where: str) -> list[str]:
    errors: list[str] = []
    pattern = ID_PATTERNS[kind]
    seen: set[str] = set()
    dups: set[str] = set()
    for item in items:
        if not item:
            errors.append(f"{where}: ID が空の行がある")
            continue
        if not pattern.match(item):
            errors.append(f"{where}: ID {item!r} の形式が不正 ({pattern.pattern})")
        if item in seen:
            dups.add(item)
        seen.add(item)
    if dups:
        errors.append(f"{where}: ID が重複している: {', '.join(sorted(dups))}")
    return errors


def check_plan(plan: Mapping) -> tuple[list[str], list[str], set[str], list[dict]]:
    errors: list[str] = []
    warnings: list[str] = []

    meta = plan.get("meta")
    if not isinstance(meta, Mapping):
        errors.append("plan.toml: [meta] セクションがない")
    else:
        for key in REQUIRED_META_KEYS:
            val = meta.get(key)
            if not isinstance(val, str) or not val.strip():
                errors.append(f"plan.toml [meta]: {key} が空または未設定")
        if meta.get("proficiency") not in PROFICIENCIES:
            errors.append(f"plan.toml [meta]: proficiency は {'/'.join(PROFICIENCIES)} のいずれか")
        if meta.get("goal") not in GOALS:
            errors.append(f"plan.toml [meta]: goal は {'/'.join(GOALS)} のいずれか")

    raw_issues = plan.get("issues", [])
    if not isinstance(raw_issues, list) or not raw_issues:
        errors.append("plan.toml: [[issues]] が 1 件以上必要")
        raw_issues = []
    issue_ids_list: list[str] = []
    for idx, issue in enumerate(raw_issues, start=1):
        if not isinstance(issue, Mapping):
            errors.append(f"plan.toml [[issues]] #{idx}: テーブル形式ではない")
            continue
        iid = str(issue.get("id", "")).strip()
        issue_ids_list.append(iid)
        for field in ("title", "question", "outcome"):
            if not str(issue.get(field, "")).strip():
                errors.append(f"plan.toml [[issues]] {iid or f'#{idx}'}: {field} が空")
    errors.extend(check_unique_ids(issue_ids_list, "issue", "plan.toml [[issues]]"))
    issue_ids = {iid for iid in issue_ids_list if iid}

    raw_relations = plan.get("relations", [])
    if len(issue_ids) >= 2 and not raw_relations:
        warnings.append("plan.toml: 論点が 2 個以上あるが [[relations]] が未記述")
    for idx, rel in enumerate(raw_relations, start=1):
        if not isinstance(rel, Mapping):
            errors.append(f"plan.toml [[relations]] #{idx}: テーブル形式ではない")
            continue
        src, kind, dst = str(rel.get("from", "")), str(rel.get("kind", "")), str(rel.get("to", ""))
        if src not in issue_ids or dst not in issue_ids:
            errors.append(f"plan.toml [[relations]] #{idx}: 存在しない論点 ID ({src!r} -> {dst!r})")
        if src == dst and src:
            errors.append(f"plan.toml [[relations]] #{idx}: 自己参照 ({src})")
        if kind not in RELATION_KINDS:
            errors.append(f"plan.toml [[relations]] #{idx}: kind {kind!r} は定義外")

    raw_pages = plan.get("pages", [])
    if not isinstance(raw_pages, list) or not raw_pages:
        errors.append("plan.toml: [[pages]] が 1 件以上必要")
        raw_pages = []
    pages: list[dict] = []
    page_ids_list: list[str] = []
    for idx, page in enumerate(raw_pages, start=1):
        if not isinstance(page, Mapping):
            errors.append(f"plan.toml [[pages]] #{idx}: テーブル形式ではない")
            continue
        pid = str(page.get("id", "")).strip()
        role = str(page.get("role", "")).strip()
        part = str(page.get("part", "main")).strip()
        title = str(page.get("title", "")).strip()
        for_page = page.get("for_page")
        p_issues = page.get("issues", [])
        page_ids_list.append(pid)
        if role not in PAGE_ROLES:
            errors.append(f"plan.toml [[pages]] {pid or f'#{idx}'}: role {role!r} は定義外")
        if part not in PAGE_PARTS:
            errors.append(f"plan.toml [[pages]] {pid or f'#{idx}'}: part {part!r} は {'/'.join(PAGE_PARTS)} のいずれか")
        if not title:
            errors.append(f"plan.toml [[pages]] {pid or f'#{idx}'}: title が空")
        if not isinstance(p_issues, list):
            errors.append(f"plan.toml [[pages]] {pid or f'#{idx}'}: issues は配列である必要がある")
            p_issues = []
        for iid in p_issues:
            if iid not in issue_ids:
                errors.append(f"plan.toml [[pages]] {pid}: 未知の issue_id {iid!r}")
        pages.append({"id": pid, "role": role, "part": part, "issues": list(p_issues), "title": title, "for_page": for_page})
    errors.extend(check_unique_ids(page_ids_list, "page", "plan.toml [[pages]]"))

    # Q&A ペアの隣接・for_page・全論点カバレッジを検証する。
    explained_issues: set[str] = set()
    checked_issues: set[str] = set()
    for i, page in enumerate(pages):
        if page["role"] == "explain" and page["part"] == "main":
            explained_issues.update(page["issues"])
        elif page["role"] == "question":
            if i + 1 >= len(pages) or pages[i + 1]["role"] != "answer":
                errors.append(f"plan.toml [[pages]] {page['id']}: question の直後に answer がない")
            else:
                ans = pages[i + 1]
                if ans["for_page"] != page["id"]:
                    errors.append(f"plan.toml [[pages]] {ans['id']}: for_page ({ans['for_page']!r}) が直前の {page['id']} と一致しない")
                if set(ans["issues"]) != set(page["issues"]):
                    errors.append(f"plan.toml [[pages]] {page['id']}/{ans['id']}: question と answer の issues が一致しない")
                checked_issues.update(page["issues"])
        elif page["role"] == "answer":
            if i == 0 or pages[i - 1]["role"] != "question":
                errors.append(f"plan.toml [[pages]] {page['id']}: answer の直前に question がない")

    for iid in sorted(issue_ids - explained_issues):
        errors.append(f"plan.toml: 論点 {iid} を扱う本編 explain ページがない")
    for iid in sorted(issue_ids - checked_issues):
        errors.append(f"plan.toml: 論点 {iid} を確認する question/answer ペアがない")

    return errors, warnings, issue_ids, pages


def check_sources_and_claims(
    sources: Sequence[Mapping[str, str]],
    claims: Sequence[Mapping[str, str]],
    issue_ids: set[str],
) -> tuple[list[str], list[str], dict[str, Mapping[str, str]], dict[str, Mapping[str, str]]]:
    errors: list[str] = []
    warnings: list[str] = []

    errors.extend(check_unique_ids([r["source_id"] for r in sources], "source", "sources.csv"))
    source_map = {r["source_id"]: r for r in sources if r["source_id"]}
    for r in sources:
        where = f"sources.csv {r['source_id'] or '(IDなし)'}"
        if r["source_type"] not in SOURCE_TYPES:
            errors.append(f"{where}: source_type {r['source_type']!r} は定義外")
        for col in ("title", "url_or_path", "inspected_scope", "retrieved_at"):
            if not r[col]:
                errors.append(f"{where}: {col} が空")
    if sources and not any(r["source_type"] in PRIMARY_SOURCE_TYPES for r in sources):
        warnings.append("sources.csv: 一次資料 (official/paper/author-report/reproduction) が 1 件もない")

    errors.extend(check_unique_ids([r["claim_id"] for r in claims], "claim", "claims.csv"))
    claim_map = {r["claim_id"]: r for r in claims if r["claim_id"]}
    main_issues: set[str] = set()
    has_limitation = False
    for r in claims:
        where = f"claims.csv {r['claim_id'] or '(IDなし)'}"
        dest = r["destination"]
        ev = r["evidence_type"]
        if ev not in EVIDENCE_TYPES:
            errors.append(f"{where}: evidence_type {ev!r} は定義外")
        if dest not in DESTINATIONS:
            errors.append(f"{where}: destination {dest!r} は {'/'.join(DESTINATIONS)} のいずれか")
            continue
        if dest == "excluded":
            if not r["limitations"]:
                errors.append(f"{where}: excluded だが limitations (除外理由) が空")
            continue
        if not r["proposition"]:
            errors.append(f"{where}: proposition が空")
        if not r["condition"]:
            errors.append(f"{where}: condition が空")
        if r["issue_id"] not in issue_ids:
            errors.append(f"{where}: issue_id {r['issue_id']!r} が plan.toml の [[issues]] にない")
        elif dest == "main":
            main_issues.add(r["issue_id"])
        if r["limitations"]:
            has_limitation = True
        cited = split_ids(r["source_ids"])
        if ev == "unavailable":
            if not r["limitations"]:
                errors.append(f"{where}: unavailable だが limitations に未取得内容がない")
            if dest == "main":
                warnings.append(f"{where}: 本編主張が unavailable (依頼者へ未確認事項として伝える)")
        elif not cited:
            errors.append(f"{where}: source_ids が空")
        for sid in cited:
            if sid not in source_map:
                errors.append(f"{where}: 出典 {sid} が sources.csv にない")

    for iid in sorted(issue_ids - main_issues):
        errors.append(f"claims.csv: 論点 {iid} に destination=main の主張が 1 件もない")
    if claims and not has_limitation:
        warnings.append("claims.csv: 採用主張の limitations がすべて空 (反例や成立限界を確認する)")

    return errors, warnings, source_map, claim_map


def run_typst(workspace: Path, subcommand: str, *args: str) -> subprocess.CompletedProcess[str]:
    env = os.environ.copy()
    existing = env.get("MISE_TRUSTED_CONFIG_PATHS", "")
    env["MISE_TRUSTED_CONFIG_PATHS"] = f"{workspace}:{existing}" if existing else str(workspace)
    return subprocess.run(
        ["mise", "exec", "--", "typst", subcommand, "--root", ".", *args],
        cwd=workspace,
        env=env,
        check=False,
        capture_output=True,
        text=True,
    )


def check_rendered_metadata(
    workspace: Path,
    pages: Sequence[Mapping],
    source_map: Mapping[str, Mapping[str, str]],
    claim_map: Mapping[str, Mapping[str, str]],
    issue_count: int,
    page_count: int,
) -> tuple[list[str], list[str]]:
    errors: list[str] = []
    warnings: list[str] = []

    res = run_typst(workspace, "eval", "--in", SLIDES, "--format", "json", EVAL_EXPR)
    if res.returncode != 0:
        sys.stderr.write(res.stderr)
        return [f"{SLIDES}: typst eval によるメタデータ取得に失敗した"], warnings
    try:
        meta = json.loads(res.stdout)
    except json.JSONDecodeError as exc:
        return [f"{SLIDES}: typst eval の JSON 解析に失敗した: {exc}"], warnings

    raw_events: list[dict] = meta.get("slides", [])
    marks: list[str] = meta.get("marks", [])
    sources_rendered: list[dict] = meta.get("sources_rendered", [])

    # start / end を対にして物理ページと溢れを検査する。
    emitted: list[dict] = []
    open_slide: dict | None = None
    for ev in raw_events:
        kind = ev.get("ev")
        if kind == "start":
            if open_slide is not None:
                errors.append(f"{SLIDES}: {open_slide['id']} の終了前に {ev.get('id')} が開始された")
            open_slide = ev
        elif kind == "end":
            if open_slide is None or open_slide.get("id") != ev.get("id"):
                errors.append(f"{SLIDES}: {ev.get('id')} の start/end が対応していない")
                continue
            start_page, end_page = open_slide.get("page"), ev.get("page")
            if start_page != end_page:
                errors.append(f"{SLIDES}: {open_slide['id']} が文字溢れでページ {start_page}〜{end_page} に分割された")
            emitted.append({**open_slide, "end_page": end_page})
            open_slide = None
    if open_slide is not None:
        errors.append(f"{SLIDES}: {open_slide['id']} の end メタデータがない")

    # 物理ページ連番・総数チェック (id 付け忘れスライドや空ページも検知する)。
    actual_pages = [s["page"] for s in emitted]
    expected_pages = list(range(1, page_count + 1))
    if not errors and (len(emitted) != page_count or actual_pages != expected_pages):
        errors.append(
            f"{SLIDES}: PDF の物理ページ数 ({page_count}) と id 付きスライド数 ({len(emitted)}) が一致しない "
            "(id 未指定のスライド、空ページ、または改ページ溢れを確認)"
        )

    # plan.toml の [[pages]] と順序・role・for_id を照合する。
    planned_seq = [(p["id"], p["role"]) for p in pages]
    emitted_seq = [(s["id"], s["role"]) for s in emitted]
    if planned_seq != emitted_seq:
        missing = [pid for pid, _ in planned_seq if pid not in {sid for sid, _ in emitted_seq}]
        extra = [sid for sid, _ in emitted_seq if sid not in {pid for pid, _ in planned_seq}]
        detail = []
        if missing:
            detail.append(f"未実装: {', '.join(missing)}")
        if extra:
            detail.append(f"計画外: {', '.join(extra)}")
        if not detail:
            detail.append("順序または role が一致しない")
        errors.append(f"{SLIDES}: plan.toml の [[pages]] と実スライドが一致しない ({' / '.join(detail)})")

    part_by_page = {p["id"]: p["part"] for p in pages}
    for_page_by_id = {p["id"]: p["for_page"] for p in pages}

    used_main_claims: set[str] = set()
    used_detail_claims: set[str] = set()
    used_sources: set[str] = set()

    for s in emitted:
        pid, role = s["id"], s["role"]
        part = part_by_page.get(pid, "main")
        s_claims: list[str] = s.get("claims") or []
        if role == "answer" and for_page_by_id.get(pid) != s.get("for_id"):
            errors.append(f"{SLIDES} {pid}: for-id ({s.get('for_id')!r}) が plan.toml の for_page ({for_page_by_id.get(pid)!r}) と一致しない")
        if role in ("explain", "answer") and not s_claims:
            errors.append(f"{SLIDES} {pid}: role={role} だが claims が空")
        for cid in s_claims:
            if cid not in claim_map:
                errors.append(f"{SLIDES} {pid}: 未知の claim_id {cid!r}")
                continue
            row = claim_map[cid]
            dest = row["destination"]
            if dest == "excluded":
                errors.append(f"{SLIDES} {pid}: excluded の主張 {cid} が参照されている")
            elif part == "main":
                used_main_claims.add(cid)
            else:
                used_detail_claims.add(cid)
            used_sources.update(split_ids(row["source_ids"]))

    for cid, row in claim_map.items():
        if row["destination"] == "main" and cid not in used_main_claims:
            errors.append(f"{SLIDES}: 本編採用 (main) の主張 {cid} が本編スライドで一度も参照されていない")
        elif row["destination"] == "detail" and cid not in used_detail_claims:
            errors.append(f"{SLIDES}: 付録採用 (detail) の主張 {cid} が付録スライド (part=\"detail\") で一度も参照されていない")

    for sid in marks:
        if sid not in source_map:
            errors.append(f"{SLIDES}: #source-mark({sid!r}) が sources.csv にない")
        used_sources.add(sid)

    rendered_source_ids: set[str] = set()
    for block in sources_rendered:
        rendered_source_ids.update(block.get("rendered") or [])
    for sid in sorted(used_sources - rendered_source_ids):
        errors.append(f"{SLIDES}: 参照された出典 {sid} が #sources-slide に描画されていない")

    unused_sources = sorted(set(source_map) - used_sources)
    if unused_sources:
        warnings.append(f"sources.csv: 未使用の出典がある (反証調査の残置ならそのまま可): {', '.join(unused_sources)}")
    if issue_count >= 2 and len(used_sources) < 2:
        warnings.append(f"論点が {issue_count} 個あるが、参照済み出典が {len(used_sources)} 件のみ")

    return errors, warnings


def compile_and_render(workspace: Path) -> RenderResult:
    errors: list[str] = []
    pdf = run_typst(workspace, "compile", SLIDES, PDF)
    sys.stderr.write(pdf.stderr)
    if pdf.returncode != 0:
        return RenderResult(errors=[f"{SLIDES}: コンパイルに失敗した"], page_count=0)
    if FONT_WARNING in pdf.stderr:
        errors.append("フォントが見つからない。references/typst-deck.md のフォントを入れるか、差し替えを依頼者へ伝える")

    renders = workspace / RENDERS
    renders.mkdir(parents=True, exist_ok=True)
    for stale in renders.glob("page-*.png"):
        stale.unlink()
    png = run_typst(workspace, "compile", "--format", "png", "--ppi", "144", SLIDES, f"{RENDERS}/page-{{0p}}.png")
    if png.returncode != 0:
        sys.stderr.write(png.stderr)
        return RenderResult(errors=[*errors, "ページ画像の描画に失敗した"], page_count=0)
    pages = sorted(renders.glob("page-*.png"))

    cells = ",\n".join(
        f'[#image("{page.name}", width: 100%) #align(center, text(size: 9pt)[{index}])]'
        for index, page in enumerate(pages, start=1)
    )
    contact_source = renders / "contact.typ"
    contact_source.write_text(
        "#set page(width: 1400pt, height: auto, margin: 12pt)\n"
        f"#grid(columns: {CONTACT_COLUMNS}, gutter: 10pt,\n{cells}\n)\n",
        encoding="utf-8",
    )
    contact = run_typst(workspace, "compile", "--format", "png", "--ppi", "96", f"{RENDERS}/contact.typ", f"{RENDERS}/contact.png")
    contact_source.unlink()
    if contact.returncode != 0:
        sys.stderr.write(contact.stderr)
        errors.append("一覧画像の作成に失敗した")
    return RenderResult(errors=errors, page_count=len(pages))


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("workspace", type=Path)
    parser.add_argument("--plan-only", action="store_true", help="plan.toml / sources.csv / claims.csv の整合性のみ検査する")
    args = parser.parse_args()
    workspace = args.workspace.expanduser().resolve()

    plan, plan_load_errors = read_plan(workspace / "plan.toml")
    sources, source_load_errors = read_csv_table(workspace / "sources.csv", SOURCE_COLUMNS)
    claims, claim_load_errors = read_csv_table(workspace / "claims.csv", CLAIM_COLUMNS)

    errors = [*plan_load_errors, *source_load_errors, *claim_load_errors, *find_todos(workspace, args.plan_only)]
    warnings: list[str] = []

    issue_ids: set[str] = set()
    pages: list[dict] = []
    if plan:
        p_err, p_warn, issue_ids, pages = check_plan(plan)
        errors.extend(p_err)
        warnings.extend(p_warn)

    source_map: dict[str, Mapping[str, str]] = {}
    claim_map: dict[str, Mapping[str, str]] = {}
    if not source_load_errors and not claim_load_errors:
        sc_err, sc_warn, source_map, claim_map = check_sources_and_claims(sources, claims, issue_ids)
        errors.extend(sc_err)
        warnings.extend(sc_warn)

    page_count = 0
    if not args.plan_only:
        rendered = compile_and_render(workspace)
        errors.extend(rendered.errors)
        page_count = rendered.page_count
        if rendered.page_count > 0 and plan and not source_load_errors and not claim_load_errors:
            m_err, m_warn = check_rendered_metadata(workspace, pages, source_map, claim_map, len(issue_ids), page_count)
            errors.extend(m_err)
            warnings.extend(m_warn)
        print(f"PDF: {workspace / PDF}")
        print(f"ページ数: {page_count}")
        print(f"ページ画像と一覧画像: {workspace / RENDERS}")

    if warnings:
        print(f"\n警告 {len(warnings)} 件:")
        for warning in warnings:
            print(f"- {warning}")
    if errors:
        print(f"\n問題 {len(errors)} 件:")
        for error in errors:
            print(f"- {error}")
        return 1
    print("\n検査を通過した。" + ("" if args.plan_only else "全ページの画像を目で確かめる。"))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
