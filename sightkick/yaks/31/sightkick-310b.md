---
id: sightkick-310b
title: Try sightkick on the burrito demo app (author webmcp.tools.yaml, build IR, verify via extension)
status: shorn
type: task
priority: 2
created: '2026-08-31T14:40:47Z'
tags:
- eval
- generator
---

First real-ish target: the burrito demo app (5-view ordering flow) at localhost:5173, which already has a .sightmap corpus. Author examples/burrito/webmcp.tools.yaml (corpus -> the app's own .sightmap), sightkick build -> IR, load as a LOCAL corpus in the extension matched to localhost:5173, verify end-to-end via sightmap browser + (optionally) a real agent. Exercises the corpus seam ([sightkick-a879](/sightkick/yaks/a8/sightkick-a879.md)) and surfaces real authoring friction (nested component targeting, journeys across real navigations).

#### 2026-08-31T14:49:52Z

DONE + live-verified on the real burrito app (localhost:5173, SPA, no WebMCP of its own). Authored examples/burrito/webmcp.tools.yaml (corpus -> the app's own .sightmap) -> go run . build -> 7 view-scoped tools + ordering journey, 0 diagnostics. Seeded as a LOCAL corpus in the extension (the corpus seam), injected at document_start -> mode injected, view-scoped tools per view. Drove the FULL flow via executeTool: list_menu (5 items) -> open_item Classic Burrito -> choose_option steak/guacamole -> add_to_cart -> view_cart -> go_to_checkout -> place_order = 'Order BC-5H01EV'. place_order folds the cross-view read (click SummaryCta, wait_for .confirmation-order-id via css escape hatch, return id) which works because SPA = same document. Findings: (1) whole author->build->inject->drive loop works on a real app; (2) parent-scoped selection is the one real gap (repeated option label 'none', no-placeholder delivery fields) -> filed follow-up; (3) sightmap's synthetic click didn't fire the Preact CTA handler but our runtime .click() does (validates UI-driven approach); (4) content is async (SW latency) but tools register by route immediately + agents naturally pace. Committed 14f9aa1.