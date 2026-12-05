---
id: sightkick-bc68
title: Property 'within' extraction uses querySelector as a shortcut for component matching
status: shorn
type: decision
priority: 3
created: '2026-09-02T01:05:38Z'
tags:
- runtime
- generator
---

The runtime resolves an extractor's 'within' with a single el.querySelector(within) rather than sightmap component-matching (containment + first-match within the matched subtree + first-match-wins ownership). Deliberate: the runtime is IR-only (the firewall — no sightmap matcher in TS). Fidelity gap: querySelector's first descendant match can differ from the component the lib would pick when the child selector is generic or ownership rules exclude a node. Decide: is the approximation sufficient (document it), or enrich the IR so the runtime can honor component-scoped first-match without importing the matcher? Surfaced generalizing the Comp.prop resolution fix ([sightkick-b2a8](/sightkick/yaks/b2/sightkick-b2a8.md)) on jetblue. NOTE: multi-selector is NOT part of this — it's fixable in the flat form (querySelector accepts a selector list); see the hardening yak.

#### 2026-09-02T01:18:26Z

HAIRINESS ASSESSMENT (for the decision). The easy ~95% is ALREADY faithful: querySelector uses the browser's native CSS engine (:has/:is/:not/attr all real), so live CSS matching + descendant scoping + first-in-document-order match all match the spec's intent — arguably MORE faithful to a live DOM than sightmap's own OFFLINE matcher, which is the approximation. The only genuine gap is cross-component OWNERSHIP / first-match-WINS: sightmap assigns each node to one owning component by precedence, so a generic child selector could match a node the spec attributes to a DIFFERENT component; querySelector just takes the first descendant. To honor that faithfully the runtime would need the full component registry + precedence and run node->component assignment == PORTING the Go matcher into TS: violates the IR firewall + the no-reimplementation principle ([sightkick-1263](/sightkick/yaks/12/sightkick-1263.md)), bloats the 16KB runtime, and trades one approximation for another (offline matcher vs live browser). The generator can't pre-encode ownership either: it has selectors but no DOM at compile time, and ownership is a render-time property. Divergence is bounded (only within an already-matched element, only when a child selector is generic enough to hit a foreign-owned node first) and is usually AUTHOR-AVOIDABLE (specific child selectors). RECOMMENDATION: keep querySelector; document the ownership caveat; optionally have the generator emit slightly-more-specific/':scope'-anchored within where cheap; revisit a gated 'faithful mode' only if a real corpus hits an ownership-divergence bug.

#### 2026-09-02T03:10:09Z

DECISION LANDED: keep querySelector for within-extraction; documented the ownership caveat in dom.ts extract(). No code change beyond the doc note (faithful mode = porting the Go matcher into TS, rejected per the hairiness assessment). Committed d87ad48.