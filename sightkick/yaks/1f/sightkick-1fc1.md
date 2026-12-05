---
id: sightkick-1fc1
title: 'Spike: does document.modelContext support resources/prompts?'
status: shorn
type: spike
priority: 1
created: '2026-08-29T16:50:24Z'
parent: sightkick-ce11
tags:
- spike
- webmcp
---

Determine whether document.modelContext exposes MCP resources and prompts, or tools only. If tools-only: project ambient context (current view + memory hazards) and skills/recipes down to tool-shaped polyfills (get_context, list_recipes) in standalone mode, and expose real resources/prompts via the extension MCP endpoint. Deliverable: capability findings + the projection plan.

#### 2026-08-29T22:22:54Z

ANSWERED: document.modelContext is TOOLS-ONLY today. No resources/prompts in the API. 'Skills Integration' (coordinating multiple tools for a user journey) is an OPEN question (webmcp Issue #161). => Project ambient context (current view + memory hazards) and recipes down to tool-shaped polyfills (get_context, list_recipes) in standalone mode. Also note: WebMCP Service Workers explainer (docs/service-workers.md) covers background discovery/JIT worker install (relevant to [sightkick-26d7](/sightkick/yaks/26/sightkick-26d7.md)); Issue #135 cross-document tool response == our cross-page journey problem (unsolved at platform level -> validates off-heap state).