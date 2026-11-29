---
name: research-synthesis
description: "Use for a bounded source-backed investigation, comparison of alternatives, or adoption recommendation. Do not use when the primary goal is to understand a concept, mechanism, or design rationale, even if facts need checking; also exclude implementation-only tasks and multi-stage subagent research."
allowed-tools: Read, Glob, Grep, WebFetch, WebSearch, Bash(kaggle:*)
---

# Research Synthesis

Source-backed research workflow for findings, comparisons, and adoption decisions.
Choose by the requested outcome: conceptual explanations are outside this skill's scope.
For substantial Japanese technical explanations, including in chat, use `japanese-tech-generation`.
Use `references/report-format.md` when you need a full comparison memo, option matrix, or recommendation write-up.

## Core Rules

- Prefer primary sources: official docs, source code, papers, specs, benchmark repositories
- Compare plausible approaches when the user's question or decision requires alternatives
- Research first; do not jump to implementation advice until the evidence is organized

## Workflow

### Step 1: Define the research target

Clarify:

- what exact question must be answered
- whether the target is a repo, paper, API, tool, architecture, or product choice
- whether the user needs a recommendation, a neutral summary, or a decision memo

### Step 2: Gather sources

Collect the minimum set of sources needed to answer the question:

- local codebase and configs if the question is project-specific
- official docs and source repos for implementation behavior
- papers, benchmarks, changelogs, and standards for claims about performance or correctness

For a Kaggle competition, dataset, notebook, model, benchmark, or community discussion, read `references/kaggle-discussions.md` before collecting. Use the official Kaggle CLI for topic discovery and comment trees; use the web only for content or stable links that the CLI does not expose.

If a source is large, skim structure first and then read only the relevant sections.

### Step 3: Extract claims

For each important claim, capture:

- claim
- source and provenance
- scope or assumptions
- evidence state from the global `Evidence and Inference` contract
- confidence or remaining verification need

Do not merge multiple claims together if they depend on different evidence.

### Step 4: Compare and synthesize

Select the dimensions that affect the user's question or decision:

- trade-offs
- prerequisites
- failure modes
- compatibility constraints
- maintenance cost
- performance or quality impact

These are investigation criteria, not a mandatory outline for the answer.
Use the report formats in `references/report-format.md` when a comparison memo is needed.

### Step 5: Recommend

When the user wants a recommendation:

1. state the best option for the user's constraints
2. explain why the alternatives lose
3. call out what would change your recommendation

## Output Expectations

- cite sources directly in the answer when using web or docs
- keep the final answer compressed unless the user asks for a full memo

$ARGUMENTS
