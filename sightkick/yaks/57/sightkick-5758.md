---
id: sightkick-5758
title: Rich returns (IDs+summary) + read-after-navigate + transition tools (SPA vs MPA)
status: shorn
type: task
priority: 2
created: '2026-08-30T18:49:14Z'
parent: sightkick-9a2f
tags:
- generator
- runtime
---

Mutating tools fold in a result read returning machine handles (IDs) + human summary. Transition (navigation-causing) tools: same-doc (SPA, clean) vs cross-doc (MPA: result-is-on-next-page; strong read-after-navigate breadcrumb). Handle the abandoned-promise/return-then-navigate question.

#### 2026-08-30T19:28:46Z

Core DONE. Compiler: after_navigation guidance now keys off a VIEW CHANGE between adjacent journey tools (robust to app-driven nav; no navigate-op needed). examples/search (2-view: Search->Results) with a transition tool (fill+click the real button), rich returns (ResultItem id via attr=data-id + title/price). Runtime: VIEW-SCOPED registration (boot registers only tools whose ensureView matches current path; re-boot per page = per-view tool set) + boot currentPath option. Runtime test drives the generated search IR across a simulated nav: /->[search], search result carries after_navigation guidance (=read-after-navigate), /results->[list_results,set_sort], rich items. Golden+shape tests (Go), 18 runtime tests, all green. REMAINING (split to follow-ups): SPA same-document transition handling (re-register on route change w/o full reload); served browser demo + agent-driven verification via sightmap browser.