---
id: sightkick-29ab
title: StateStore seam + backends (bg SW / sessionStorage)
status: dead
type: decision
priority: 1
created: '2026-08-29T16:51:07Z'
parent: sightkick-b60e
depends_on:
- sightkick-26d7
tags:
- runtime
---

Tools never touch storage directly; they use a StateStore seam (get/set/clear, keyed by jobId+tab). Backends: extension background SW (durable, cross-origin, cross-tab) when mediated; sessionStorage for per-tab journey state + localStorage for durable budgets/idempotency when standalone. The content script injects the mediated provider before the bundle boots. Backend matrix depends on the SW-feasibility spike.

#### 2026-08-30T00:51:26Z

Standalone half DONE (src/state.ts): StateStore seam (get/set/remove/keys) + WebStorageStateStore(sessionStorage/localStorage) + MemoryStateStore + createStandaloneStateStore(). Injected into boot + journey runner. Mediated bg-SW backend still pending [sightkick-26d7](/sightkick/yaks/26/sightkick-26d7.md).