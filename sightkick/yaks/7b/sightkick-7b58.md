---
id: sightkick-7b58
title: 'Standalone cross-page journeys: StateStore(sessionStorage) + journey runner + boot integration'
status: shorn
type: task
priority: 1
created: '2026-08-30T00:44:36Z'
parent: sightkick-b60e
tags:
- runtime
---

The spine. StateStore seam (get/set/remove/keys) with sessionStorage backend (per-tab journey state) + memory backend for tests. Journey IR (stages: view/route/guard/steps; navigate=stage transition). JourneyRunner: Job {journey,stage(PC),params,collected,status} persisted off-heap; drive() runs same-page stages, persists-then-navigates on transitions (survives real nav); guards make re-entry idempotent (handles login-redirect resume). boot registers start_/continue_ journeys as DYNAMIC tools per page+state (toolchange). Headless test simulates a real navigation (wizard + collect-across-pages + guard). Partially satisfies [sightkick-29ab](/sightkick/yaks/29/sightkick-29ab.md) (standalone half; mediated backend awaits [sightkick-26d7](/sightkick/yaks/26/sightkick-26d7.md)) and [sightkick-9442](/sightkick/yaks/94/sightkick-9442.md).

#### 2026-08-30T00:51:26Z

DONE. state.ts + journey.ts + boot integration + index exports; navigate step gained optional locators (click real control). 22 runtime tests green (6 new journey), typecheck + bundle (18.5kb) clean, Go side untouched/green.