---
id: sightkick-9206
title: 'Eval: guidance static-lint (journey-graph coverage)'
status: shorn
type: task
priority: 2
created: '2026-08-30T19:03:50Z'
parent: sightkick-9a2f
tags:
- eval
- generator
---

Compile-time checks on the journey/guidance graph: unknown tool refs in journeys (candidates), orphan tools (in no journey), dangling/unreachable suggestions, look-ahead pointing at a view with no matching tool, transition edges whose target view mismatches the tool's navigate target. Cheap automated eval at generate time.

#### 2026-08-31T21:50:56Z

DELIVERED v1 guidance lint: unknown-tool-ref (pre-existing, error+candidates) + journey self-loop (new, error). Committed 7a66612. Orphan-tool coverage DEFERRED (split to follow-up): an unconditional warning fires on legitimately-standalone auxiliary tools (set_sort/set_field/clear_completed) — high false-positive rate; needs a per-tool intent marker or --strict. Other proposed checks (view-mismatch, dangling look-ahead) are N/A in the atomic-tool model: a suggestion's view is defined by its target tool, and navigation is a side-effect with no declared target to mismatch.