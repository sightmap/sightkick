---
id: sightkick-abdb
title: 'Structured, semantic tool errors: scoped-query match failures report the matched scope + available candidates'
status: hairy
type: feature
priority: 2
created: '2026-09-02T22:02:26Z'
tags:
- runtime
---

Motivated by a jetblue select_fare failure (tracked jetblue-side in the sites yak farm): a scoped compquery like FlightCard[flight_no*=X] FareOption[cabin=Y] failed with an opaque error (no element for query [cb-flight-result-item, ... jb-card.cb-fare-card]). The flat string hides WHICH segment missed, so an agent brute-forces the wrong axis before stumbling onto the right one. Clearer, more semantic errors let agents self-correct.

Plan - a runtime error facility for scoped-query resolution:
1. Staged resolution: resolve a scoped/compound query segment by segment; on failure, capture the last segment that matched (the scope) and the first that did not (the leaf).
2. Structured error shape instead of a flat string: { code, failing_segment, matched_scope (component + identifying props), candidates? } surfaced in the tool result so an agent gets actionable data, not a CSS dump.
3. Semantic codes: SCOPE_NOT_FOUND (an ancestor segment missed) vs LEAF_NOT_FOUND (scope matched, leaf filter missed) vs AMBIGUOUS (multiple matches where one was expected).
4. Candidate listing: when the failing segment filters on a property (e.g. [cabin=Y]), report the observed values of that property across the matched siblings - e.g. available cabins on FlightCard[flight_no=UA 2294]: Economy, Business/First.
5. General, not jetblue-specific: benefits every tool with a scoped step (search/burrito/todo). Primarily a runtime/executor change; the generator already carries the query structure in the IR, though it may need to expose per-segment structure.

Motivating consumer: the jetblue select_fare helpful-error yak is blocked on this facility and is tracked abstractly in the sites yak farm (no cross-repo refs).
