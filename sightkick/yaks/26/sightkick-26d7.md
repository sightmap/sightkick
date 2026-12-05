---
id: sightkick-26d7
title: 'Spike: confirm 3rd-party SW registration is infeasible from an extension'
status: dead
type: spike
priority: 1
created: '2026-08-29T16:50:24Z'
parent: sightkick-ce11
tags:
- spike
---

Confirm that an extension cannot register a service worker onto a third-party origin (SW script must be same-origin; no blob/data URLs). If confirmed: SW-as-orchestrator is direct-install-only; the extension uses its own background SW as the cross-origin orchestrator, and sessionStorage/localStorage back the standalone StateStore. Deliverable: confirmation + the StateStore backend matrix.
