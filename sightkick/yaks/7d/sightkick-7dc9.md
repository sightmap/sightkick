---
id: sightkick-7dc9
title: Composition (inline sub-sequences) + ensure_view + guidance graph
status: shorn
type: decision
priority: 2
created: '2026-08-29T16:50:24Z'
parent: sightkick-9a2f
depends_on:
- sightkick-d5e6
tags:
- generator
---

Named reusable fragments (ensure_on_search, open_product) the compiler inlines into tools, so composite tools are one agent call: fewer LLM turns, DRY navigation. ensure_view:X is idempotent self-positioning (already there -> no-op; else navigate, itself a resumable mini-journey), replacing the reject-only require_view. Depends on the IR and the resumable state machine.

#### 2026-08-30T20:08:56Z

Insight from the ChatGPT run: set_sort returned ONLY guidance, forcing an extra list_results turn to see the reorder. Refinement: fold the read into SAME-VIEW state-changing tools (set_sort should return the reordered items = rich return), reserving 'call X next' guidance for the CROSS-VIEW case (search->results, where the read is on the next view). Composition/rich-return-on-mutation cuts turns.

#### 2026-08-30T20:29:31Z

Fold-in shipped for set_sort: it now clicks #sort AND collects the reordered .result rows, returning items[] in one call (no 'call list_results next' guidance). Confirmed live. Cross-view case (search->list_results) still uses after_navigation guidance as intended. Remaining under this yak: reusable named fragments / ensure_on_search-style composition (not yet built).

#### 2026-09-01T00:16:00Z

CLOSING as superseded (user agreed). The original motivation (fewer LLM turns / DRY navigation) is served by the two pieces already shipped under this yak: cross-view guidance breadcrumbs + same-view fold-in rich returns. Composite cross-view tools are in real tension with the atomic + view-scoped + guidance model (which is working, live-verified) and would re-introduce mini-sequencing/executor complexity we deliberately removed. Our 3 manifests also have ~no duplicated step sequences to DRY. If compositional journeys become important later we'll notice the pull and gravitate to it naturally; not building fragments now.