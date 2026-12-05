---
id: sightkick-9855
title: Journeys = compiled guidance graph (view-scoped + look-ahead breadcrumbs)
status: shorn
type: task
priority: 1
created: '2026-08-30T18:49:14Z'
parent: sightkick-9a2f
tags:
- generator
- runtime
---

Slice 2. Manifest journeys: become a transition graph over atomic tools. Compiler projects it into IR guidance: per-view next-step suggestions (union across journeys touching the view; deduped, capped) + look-ahead (future-view capabilities, framed as not-yet-callable). Runtime appends guidance to every tool response (primary channel; more reliable than toolchange). New multi-view guided example + tests.

#### 2026-08-30T19:08:16Z

Mechanism DONE + tested. Manifest journeys: (steps as bare tool name or {tool,reason}) compile into per-tool Suggestion[] guidance (Go ir.Suggestion + Tool.Guidance; TS mirror). Edge a->b: when=after_navigation+view if a navigates to b's view, else now; successors unioned/deduped across journeys. Runtime attaches guidance to every ToolResult (the reliable channel). Diagnostics: compile.journey-ref (unknown tool + candidates), manifest.journey-short warn. todo example gained 2 journeys; golden + Go guidance/diagnostic tests + runtime guidance test green. REMAINING (folded into [sightkick-5758](/sightkick/yaks/57/sightkick-5758.md)): a multi-view example to actually exercise after_navigation/look-ahead + read-after-navigate, since that needs transition tools. Per-view (not-yet-called) guidance deferred (get_context tool) until we see if it's needed.