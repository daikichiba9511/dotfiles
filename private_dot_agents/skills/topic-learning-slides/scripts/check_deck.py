# /// script
# requires-python = ">=3.12"
# ///
"""Compile and render a topic-learning-slides workspace, then check its source and claim tables."""

import argparse
import csv
import re
import subprocess
import sys
from collections.abc import Mapping, Sequence
from collections.abc import Set as AbstractSet
from dataclasses import dataclass
from pathlib import Path

SOURCE_COLUMNS = ("source_id", "title", "url_or_path", "source_type", "inspected_scope", "limitations", "retrieved_at")
CLAIM_COLUMNS = (
    "claim_id",
    "proposition",
    "condition",
    "evidence_type",
    "source_ids",
    "counterevidence",
    "uncertainty",
    "issue_id",
    "destination",
    "exclusion_rationale",
)
DESTINATIONS = ("main", "detail", "excluded")
TODO_FILES = (
    "research/scope.md",
    "synthesis/argument-map.md",
    "synthesis/slide-outline.md",
    "synthesis/terminology.md",
    "slides/slides.typ",
)
SLIDES = "slides/slides.typ"
PDF = "slides/slides.pdf"
RENDERS = "reviews/renders"
CONTACT_COLUMNS = 4

# `(?<!:)` keeps the `//` in `https://` from being read as a Typst line comment.
TYPST_COMMENT = re.compile(r"/\*.*?\*/|(?<!:)//[^\n]*", re.DOTALL)
SOURCE_MARK = re.compile(r'#source-mark\(\s*"([^"]+)"\s*\)')
SOURCE_ENTRY = re.compile(r'#source-entry\(\s*"([^"]+)"')
ISSUE_HEADING = re.compile(r"^##\s+(I-\d+)", re.MULTILINE)
# Typst falls back to another font after this warning; Japanese glyphs then differ from the reviewed layout.
FONT_WARNING = "unknown font family"


@dataclass(frozen=True)
class RenderResult:
    errors: list[str]
    page_count: int


def read_table(path: Path, columns: tuple[str, ...]) -> list[dict[str, str]]:
    with path.open(newline="", encoding="utf-8") as handle:
        reader = csv.DictReader(handle)
        if tuple(reader.fieldnames or ()) != columns:
            raise SystemExit(f"{path}: header must be {','.join(columns)}")
        return list(reader)


def split_ids(value: str) -> list[str]:
    return [item.strip() for item in value.split(";") if item.strip()]


def find_todos(workspace: Path) -> list[str]:
    errors: list[str] = []
    for relative in TODO_FILES:
        text = (workspace / relative).read_text(encoding="utf-8")
        if relative.endswith(".typ"):
            text = TYPST_COMMENT.sub("", text)
        count = text.count("TODO")
        if count:
            errors.append(f"{relative}: TODO が {count} 個残っている")
    return errors


def check_sources(slides_text: str, sources: Sequence[Mapping[str, str]]) -> list[str]:
    errors: list[str] = []
    ledger_ids = [row["source_id"] for row in sources]
    duplicated = sorted({sid for sid in ledger_ids if ledger_ids.count(sid) > 1})
    if duplicated:
        errors.append(f"research/sources.csv: source_id が重複している: {', '.join(duplicated)}")

    body = TYPST_COMMENT.sub("", slides_text)
    marked = set(SOURCE_MARK.findall(body))
    listed = set(SOURCE_ENTRY.findall(body))
    for sid in sorted(marked - set(ledger_ids)):
        errors.append(f"{SLIDES}: 出典 {sid} が research/sources.csv にない")
    for sid in sorted(marked - listed):
        errors.append(f"{SLIDES}: 出典 {sid} が出典一覧 (#source-entry) にない")
    for sid in sorted(listed - set(ledger_ids)):
        errors.append(f"{SLIDES}: 出典一覧の {sid} が research/sources.csv にない")
    return errors


def check_claims(
    claims: Sequence[Mapping[str, str]], source_ids: AbstractSet[str], issue_ids: AbstractSet[str]
) -> list[str]:
    errors: list[str] = []
    for row in claims:
        where = f"research/claims.csv {row['claim_id'] or '(claim_id なし)'}"
        destination = row["destination"]
        if destination not in DESTINATIONS:
            errors.append(f"{where}: destination は {'/'.join(DESTINATIONS)} のいずれか (実際: {destination!r})")
            continue
        if destination == "excluded":
            if not row["exclusion_rationale"].strip():
                errors.append(f"{where}: excluded だが exclusion_rationale が空")
            continue
        if row["issue_id"] not in issue_ids:
            errors.append(f"{where}: issue_id {row['issue_id']!r} が argument-map.md の論点見出しにない")
        cited = split_ids(row["source_ids"])
        if not cited:
            errors.append(f"{where}: source_ids が空")
        for sid in cited:
            if sid not in source_ids:
                errors.append(f"{where}: 出典 {sid} が research/sources.csv にない")
    return errors


def typst(workspace: Path, *args: str) -> subprocess.CompletedProcess[str]:
    # mise reads the workspace mise.toml, which pins the Typst version.
    return subprocess.run(
        ["mise", "exec", "--", "typst", "compile", "--root", ".", *args],
        cwd=workspace,
        check=False,
        capture_output=True,
        text=True,
    )


def compile_and_render(workspace: Path) -> RenderResult:
    errors: list[str] = []
    pdf = typst(workspace, SLIDES, PDF)
    sys.stderr.write(pdf.stderr)
    if pdf.returncode != 0:
        return RenderResult(errors=[f"{SLIDES}: コンパイルに失敗した"], page_count=0)
    if FONT_WARNING in pdf.stderr:
        errors.append("フォントが見つからない。references/typst-polylux.md のフォントを入れる")

    renders = workspace / RENDERS
    renders.mkdir(parents=True, exist_ok=True)
    for stale in renders.glob("page-*.png"):
        stale.unlink()
    png = typst(workspace, "--format", "png", "--ppi", "144", SLIDES, f"{RENDERS}/page-{{0p}}.png")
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
    contact = typst(workspace, "--format", "png", "--ppi", "96", f"{RENDERS}/contact.typ", f"{RENDERS}/contact.png")
    contact_source.unlink()
    if contact.returncode != 0:
        sys.stderr.write(contact.stderr)
        errors.append("一覧画像の作成に失敗した")
    return RenderResult(errors=errors, page_count=len(pages))


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("workspace", type=Path)
    workspace = parser.parse_args().workspace.expanduser().resolve()

    sources = read_table(workspace / "research/sources.csv", SOURCE_COLUMNS)
    claims = read_table(workspace / "research/claims.csv", CLAIM_COLUMNS)
    issue_ids = set(ISSUE_HEADING.findall((workspace / "synthesis/argument-map.md").read_text(encoding="utf-8")))
    slides_text = (workspace / SLIDES).read_text(encoding="utf-8")

    errors = [
        *find_todos(workspace),
        *check_sources(slides_text, sources),
        *check_claims(claims, {row["source_id"] for row in sources}, issue_ids),
    ]
    rendered = compile_and_render(workspace)
    errors.extend(rendered.errors)

    print(f"PDF: {workspace / PDF}")
    print(f"ページ数: {rendered.page_count}")
    print(f"ページ画像と一覧画像: {workspace / RENDERS}")
    if errors:
        print(f"\n問題 {len(errors)} 件:")
        for error in errors:
            print(f"- {error}")
        return 1
    print("\n検査を通過した。全ページの画像を目で確かめる。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
