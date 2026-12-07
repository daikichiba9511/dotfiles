---
name: blast-radius
description: "Find what a change could break outside the diff (callers, consumers, serialized formats, configs, persisted data, scripts, notebooks, CI) and prove by running real code the one load-bearing fact its safety depends on. Use for /blast-radius, \"what could this break\", or \"is this change safe\"."
disable-model-invocation: true
---

# Blast Radius

Find what a change breaks somewhere else, before it ships. Listing callers is not the job; a symbol search finds those in seconds. The job is the breakage a symbol search will not show. Answer in the user's language.

## Evidence ladder

A writeup that sounds right reads as convincing whether or not it is true. For each fact the change's safety depends on, push it as far down this ladder as is cheap, and state where it stopped:

1. **Asserted.** Worthless on its own.
2. **Cited.** A real `file:line`, or the dependency's own source.
3. **Ruled out.** The failure path walked step by step and shown not to reach.
4. **Executed.** A small script or test calls the real code and fails loudly if the fact is false.
5. **Reproduced** in the running app or pipeline.

Level 4 is usually one short script that imports the same library version the project ships and calls the exact function in question. Run it in a scratch location (e.g. `/tmp/`); never edit project files.

## Workflow

1. **Read the change.** Inspect the diff, commits, and symbols added, changed, or deleted. State what it now does differently, including behavior the diff does not spell out (defaults, ordering, error paths, types).
2. **Find the load-bearing fact.** Most risky-looking changes are safe because of one fact (e.g. "this only drops cache entries that are already dead"). Name it. If it holds, most risks clear at once. Spend effort here, not on a long list of maybes.
3. **Search past the diff.** Beyond direct callers, check:
   - the dependency's source at the pinned version, plus any local patch or vendored copy
   - execution timing: async scheduling, teardown, retries, import-time side effects
   - data contracts: API/JSON shapes, DB columns, file formats, pickled/cached artifacts, checkpoints, another language reading the same bytes
   - string references symbol search misses: configs, env vars, feature flags, CLI flags, CI workflows, shell scripts, notebooks, doc examples
   - consumers outside this repo and code several hops downstream
4. **Rate each risk honestly.** Give realistic likelihood and cost. Cite a real `file:line`; a search that returns nothing is a valid answer if you show the query. Never invent a caller or an API.
5. **Prove the load-bearing fact.** Write and run the scratch script or test, and paste the command and its output. If it cannot be run, state why and mark the fact **unproven**.

## Output

- **What it does**: the change, including non-obvious behavior.
- **Load-bearing fact**: the statement, ladder level reached, and proof (or "unproven").
- **Risks**: breakage mechanism, `file:line`, likelihood and cost, and how to check.
- **Cleared**: what was checked and why it is fine, with the search query or citation.
- **Before merge**: the cheapest test or repro that catches the real bug, including the script used.

Strip private data before any of this goes somewhere public.

Adapted from pstack (MIT, Lauren Tan); see LICENSE.pstack.
