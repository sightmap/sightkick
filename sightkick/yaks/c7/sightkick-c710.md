---
id: sightkick-c710
title: Search browser demo + agent-driven verification via sightmap browser
status: shorn
type: task
priority: 2
created: '2026-08-30T19:28:46Z'
parent: sightkick-b60e
tags:
- runtime
- eval
---

Serve /  and /results pages wired to the generated search IR (real MPA navigation). Drive it agent-style with the sightmap browser CLI (examples/search/.sightmap corpus): snapshot components, invoke tools via document.modelContext, verify view-scoped tools + after_navigation guidance + rich returns in a real browser. Then hand to ChatGPT for the real-agent read.

#### 2026-08-30T19:42:46Z

DONE. demo/search.{html,js}: single-doc SPA (Search / -> Results /results) wired to the generated search IR; client routing via pushState; agent panel. serve.mjs: SPA routes (/ and /results -> search.html) + search.bundle. VERIFIED AGENT-DRIVEN via sightmap browser (0.25.0, headless, --chrome-flag=--ignore-certificate-errors, --sightmap-dir examples/search/.sightmap): snapshot shows [View: Search] then [View: Results] with ResultItem/SortControl annotated + extracted props; getTools = [search] on /, then [list_results,set_sort] on /results (SPA re-register, no reload); executeTool search navigated + returned after_navigation guidance; executeTool list_results returned {id,title,price} rows. All 19 runtime + Go tests green.