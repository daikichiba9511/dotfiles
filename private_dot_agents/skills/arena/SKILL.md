---
name: arena
description: "Run N competing subagents in isolated worktrees on the same task, judge them against an explicit rubric, pick the best base, graft the strongest parts of losing candidates by hand, and verify the merged result. Use for /arena, \"arena this\", or \"try N approaches and pick the best\"."
disable-model-invocation: true
---

# Arena

Spend multiple subagent runs to buy one stronger artifact when several plausible designs exist and a single attempt would lock in the wrong one. Answer in the user's language.

This is expensive: if the task fits one agent, say so and do it directly. If the harness cannot spawn subagents (or, in Codex, the user has not asked for them), say so and stop rather than simulating candidates inline.

## A. Frame

1. State the exact artifact each candidate produces (branch with working change, design doc, algorithm, config) and the done predicate.
2. Pick N deliberately (default 2–4). Raise only for genuinely distinct directions, not repeated luck.
3. Write a rubric of 3–6 concrete, gradeable criteria (e.g. "existing tests pass unchanged", "no new dependency", "handles empty input"). **Keep the rubric to yourself**: candidates receive only the task and constraints so they do not overfit the grader.
4. Decide whether each candidate gets a distinct design hint ("approach via X" vs "via Y") or identical briefs.
5. Isolate each candidate from the same base commit. Prefer the harness's built-in worktree isolation (e.g. `Workspace: "branch"` / `isolation: "worktree"`), or create `/tmp/arena-<slug>-<n>` on branch `arena/<slug>-<n>` (never create worktrees in `../` outside allowed boundaries). Non-code artifacts go to `/tmp/arena-<slug>/candidate-<n>/`.

## B. Fan out

Spawn all candidates in one parallel background batch with a standalone brief (candidates have zero parent context):

```text
Goal: <one sentence: what done means>
Role: Arena candidate N of M
Scope: <task, constraints, and optional design hint; do NOT include rubric>
Working location: <isolated worktree/branch or /tmp output dir; write only here>
Base: <base commit SHA>
Grounding: <file paths and docs to read>
Verify: <exact commands to run before reporting>
Report (<30 lines, no raw logs or full diffs):
  Status: PASS | ISSUES | BLOCKED
  Summary: <2-4 lines>
  Evidence: <commands run, key results, commit SHA>
  Rationale: <alternatives considered, what you rejected and why>
  Open questions: <decisions for parent>
```

Wait for all candidates. If one drops out, continue with N−1 and record it.

## C. Judge & Pick a Base

- Guard main context: read candidate code directly from each worktree, not from raw chat dumps. Score every criterion per candidate before deciding.
- When the choice is costly or close (or multiple models/vendors are available), spawn one independent read-only judge subagent — **preferring a different model/vendor than the parent** — with only the rubric and worktree paths labelled `candidate-1..N` (no rationale text). Agreement confirms the pick; disagreement means bias or an ambiguous rubric, so reread rationales before deciding.
- Pick the base a future maintainer can extend most easily without breaking invariants. On a tie, prefer the cleaner boundary or smaller API.

## D. Graft

- Walk each losing candidate once for 1–2 concrete improvements worth porting (a missed edge case, sharper test, cleaner naming).
- Fold grafts into the base **by hand** so the result stays coherent under one mental model. Never mechanically cherry-pick or average divergent designs.
- If candidates converged on one shape, ship the base without grafts. If they diverged wildly because the task was under-specified, tighten the frame and re-run.

## E. Verify & Clean Up

Run the project's real checks (tests, type-check, build, or repro) yourself on the synthesized branch — a candidate's PASS is a claim, not evidence. Remove losing worktrees and branches unless the user asks to inspect them.

## Output

Synthesized branch/artifact plus a short note: chosen base and why, rubric scores, each graft with its source, rejected approaches, dropouts, verification output, and any remaining worktrees/branches.

Adapted from pstack (MIT, Lauren Tan); see LICENSE.pstack.
