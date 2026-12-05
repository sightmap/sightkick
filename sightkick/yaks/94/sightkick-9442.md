---
id: sightkick-9442
title: Resumable journey state machine (idempotent guarded steps)
status: dead
type: decision
priority: 1
created: '2026-08-29T16:51:07Z'
parent: sightkick-b60e
depends_on:
- sightkick-29ab
tags:
- runtime
---

THE SPINE. Decompose journeys into idempotent, guarded steps; keep the program counter + accumulated state in the StateStore, not the page heap. On each document load: read active-job state, register tools/steps applicable to this view+state, then either auto-continue (mediated: background holds the agent promise open) or expose continue_<journey> (standalone: agent makes the next call). Only the resume trigger differs. Handles resume-after-redirect (login), verify-after-mutation, collect-across-pages, wizards.

#### 2026-08-30T00:51:26Z

Standalone runner DONE (src/journey.ts): Job {journey,stage(PC),params,collected,status} persisted off-heap; drive() runs same-page stages, persist-then-navigate on transitions (navigate step clicks the real control so the app navigates), guards skip satisfied stages (idempotent re-entry). resumableJourneys surfaces start_/continue_ as DYNAMIC WebMCP tools per page+state (via boot refresh + toolchange). 6 headless tests: 2-page wizard across a SIMULATED REAL navigation (fresh modelContext+boot, store persists), collect-across-pages, login-redirect resilience. Remaining: mediated auto-continue (extension) + generator emitting journeys + browser demo.