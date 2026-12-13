---
id: sightkick-985d
title: 'Idea: invariants, shared predicates judged over any record'
status: hairy
type: idea
priority: 3
created: '2026-12-13T16:34:27Z'
parent: sightkick-ae5a
---

From the preconditions design (sightkick-33cd). Some patterns are rules that should hold everywhere, not things one check asserts: UncaughtError is repeated as without: on nine checks; CountFollows (the count matches what the server reported) holds after every change, not only in two checks. A top-level invariants: section would state each once; every check's record and every captured session would be judged against them; a check could opt out (during an injected fault). Unsettled: WHEN an invariant is evaluated once hoisted out of a check (every moment, only once the page settles after a response, only over a check's drive span?), and whether it's simply an abstracted, shared predicate checks reference rather than something judged implicitly. Joel's current best guess: a shared predicate.
