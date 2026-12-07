---
name: sharpen
description: "Restate a request in your own words and, unless only a restatement was asked, rewrite it as a deeper (not bigger) prompt without starting the task. Use for /sharpen, \"sharpen this prompt\", \"in your own words\", or \"依頼を深掘りして\"."
disable-model-invocation: true
---

# Sharpen

Do not start the task. Read files only when needed to understand the request; change nothing. Answer in the user's language.

## 1. In your own words

Briefly restate what you think the user is trying to achieve, what problem sits underneath the literal request, and any key assumptions that would change the work if wrong.

- **If the user only asked for a restatement** (e.g. "in your own words", "どう理解したかだけ教えて"), stop here and ask them to confirm or correct it.

## 2. Go deeper, not bigger

Before rewriting the prompt, work through four questions concisely:

1. What would a top professional in this field do here that the user did not ask for?
2. What is the rawest primary material they would start from (raw logs, source data, actual code, primary specs) instead of an already digested summary?
3. What specific methods and tools would they use?
4. What, other than you or the user, would prove the result is right (a test, metric, repro, external reference)?

Deeper means sharper and better evidenced, not more scope. Drop anything that only adds breadth.

## 3. Rewritten prompt

Rewrite the user's prompt in a single fenced block to ask for exactly that — concise and directly usable, not a bloated specification document. Have the rewritten prompt instruct the agent to:
- prototype any choice an experiment can settle and recommend an option based on what it observed,
- leave product or preference choices that no experiment can settle to the user.

Then stop and let the user confirm, adjust, or run the rewritten prompt.

Adapted from pstack (MIT, Lauren Tan); see LICENSE.pstack.
