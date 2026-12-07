---
name: interrogate
description: "Run an adversarial multi-subagent review of a diff, PR, or design: independent adversaries try to break it, and only findings proven by a real run survive. Use for /interrogate, \"adversarial review\", \"try to break this\", or \"stress test this PR\"."
disable-model-invocation: true
---

# Interrogate

Independent adversaries try to break a change or design. A finding survives only when a run proves it. Report verified findings; never apply fixes. Answer in the user's language.

If the harness cannot spawn subagents (or, in Codex, the user has not asked for them), say so and stop rather than simulating multiple adversaries inline.

## 1. Frame

- **Scope**: what the user names. Otherwise the branch diff from its merge base with the base branch, including uncommitted changes.
- **Intent**: restate in your own words what the change must do, from the user's message, commits, and PR description. If intent is unclear, ask before fanning out — adversaries cannot break an intent nobody stated.

## 2. Fan out

Spawn N independent subagents (default 3–4) in one parallel batch. Independence is the point:

- Assign each a distinct lens: (a) correctness and edge inputs, (b) state, concurrency, and ordering, (c) error paths and partial failure, (d) contracts with callers, config, and persisted data, or (e) intent mismatch.
- Vary the model per adversary when the harness allows; otherwise vary only the lens.
- Give every adversary the same scope, intent, and brief — **never** another adversary's output or your own suspicions. A hypothesis handed over comes back "confirmed".
- Isolate each adversary in its own scratch worktree (prefer the harness's worktree isolation or `/tmp/interrogate-<n>/`) and **copy the scope's uncommitted changes into each worktree**. Repro scripts live there; never edit the original working tree.

Brief for each adversary (insert its lens and scratch path):

> Break this change. Your lens: <lens>. Prove each finding with a run against the real code: a failing test, a repro script, or command output showing the wrong behavior. Only if reviewing a pure design/plan document with no runnable code, run a probe against the current tree or give an exact file:line trace from a concrete input to the wrong outcome. Keep all repros in <scratch path>; do not edit the code under review. Report each finding with a title, the exact command, its printed output, and the output the intent requires. Leave out anything you did not run: style, naming, structure, and risks requiring a future change. No findings is a valid result.

If an adversary drops out, continue with the rest and record the dropout.

## 3. Verify

Do this yourself; never trust an adversary's confidence.

1. Rerun each finding's exact command against the real code. Keep a finding only when the output reproduces the failure and the failure breaks the stated intent.
2. **Drop the rest.** Do not list unproven speculation as findings; record only dropped counts and reasons.
3. Merge findings sharing a root cause and record which adversaries hit it independently.
4. Keep every verified finding across all adversaries (do not pick only one adversary's list).

## Output

- **Intent**: the restatement.
- **Findings** (ranked by severity): title, command, actual output, required output, how it breaks intent, and which adversaries found it. Say "no verified findings" when none survive.
- **Dropped**: per adversary, count and reason (did not reproduce, unproven, out of intent, style), plus any dropouts.
- **Scratch**: location of repro files so the user can reuse or remove them.

Adapted from pstack (MIT, Lauren Tan); see LICENSE.pstack.
