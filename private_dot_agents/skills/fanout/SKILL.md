---
name: fanout
description: "Split work into N independent slices (packages, file groups, questions, commits) or race N workers on an identical brief, run parallel subagents, and drain into one consolidated report (and sequentially merged branch if writers). Use for /fanout, \"fan out one worker per package\", or \"parallelize across these modules\"."
disable-model-invocation: true
---

# Fanout

Spend parallel subagent runs to cover many independent units of work in one pass, then drain them into a single consolidated report. Answer in the user's language.

This is expensive: if the task fits one agent, say so and do it directly. If the harness cannot spawn subagents (or, in Codex, the user has not asked for them), say so and stop rather than simulating workers inline. (In Antigravity, the built-in `/swarm` command is also available when you want an interactive shared-board swarm.)

## A. Frame and slice

1. State the done predicate and the exact consolidated report to return.
2. Choose the shape:
   - **Partition** (default): disjoint slices, full coverage required.
   - **Race**: N workers on an identical brief (e.g. hunting a flaky bug). Declare the selection rule before spawning (`first pass`, `rank all`, or `best-of`).
   - **Mixed**: partition into slices and race multiple workers on the hardest slice(s).
3. List slices explicitly (packages, file globs, questions, commit SHAs). Merge tiny slices; split oversized ones. Cap concurrency around 8 workers and run larger sets in waves.
4. **Isolate writers**: read-only workers need no worktree isolation. For writers, slices must be disjoint — if two slices need the same file, merge them or reserve that file for a final serial step owned by the parent. Give each writer its own isolated worktree (prefer the harness's worktree isolation or `/tmp/fanout-<slug>-<slice>` on branch `fanout/<slug>-<slice>`, never `../`). Only the parent merges.
5. When workers verify or measure commits, state the exact SHAs and method (command, sample count, order) in the brief and require both in the report.

## B. Fan out

Spawn all workers (per wave) in one parallel background batch with a standalone brief:

```text
Goal: <one sentence: what done means for this slice>
Role: Fanout worker for slice <S>
Scope: <exact slice, files, or question; do not touch anything outside it>
Working location: <repo path (read-only) or isolated worktree/branch (writer)>
Base: <commit SHA>
Grounding: <file paths and docs to read>
Verify: <exact commands to run before reporting>
Report (<30 lines, no raw logs or full diffs):
  Status: PASS | ISSUES | BLOCKED
  Summary: <2-4 lines>
  Evidence: <commands run, key results, commit SHA if committed>
  Issues: <every provable issue, one line each with file:line>
  Open questions: <decisions for parent>
```

## C. Aggregate & Verify

- Guard main context: read only the structured reports; open a worktree or log only to confirm a specific claim. Never paste raw worker dumps into the final answer.
- Reject any report missing required fields (status, evidence, SHAs, method) and respawn that worker once with a fresh brief; after a second miss, record a **gap** (a gap is not a pass).
- For writers: review every slice's diff, merge branches sequentially into one integration branch resolving conflicts yourself (note any conflict as a slicing defect), and **run the project's full checks yourself on the integrated result**, not only per slice.
- Clean up temporary worktrees and unkept branches, and list any left in place.

## Output

One consolidated report:

| Slice | Status | Evidence | Notes |
| --- | --- | --- | --- |

Followed by issue one-liners (`file:line`), gaps/dropouts, race rule (if used), merge and integrated verification results, and any remaining worktrees/branches.

Adapted from pstack (MIT, Lauren Tan); see LICENSE.pstack.
