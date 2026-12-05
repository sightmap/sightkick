---
id: sightkick-6456
title: 'SPA (same-document) transition handling: re-register tools on route change'
status: shorn
type: task
priority: 3
created: '2026-08-30T19:28:46Z'
parent: sightkick-b60e
tags:
- runtime
---

MPA is covered (per-page boot = per-view tools). For SPA route changes (history.pushState, no reload), the runtime should re-evaluate view-scoped registration + fire toolchange without a full boot. Needs a route-change hook. Deferred until we have an SPA example.

#### 2026-08-30T19:42:46Z

DONE + verified live. boot patches history.pushState/replaceState (guarded) + listens popstate -> fires 'sightkick:navigate' -> re-evaluates view-scoped registration on path change (no reload). Public api.refresh() added. Runtime test: pushState('/results') swaps tools search -> list_results,set_sort. Confirmed in a real browser via sightmap browser (see [sightkick-c710](/sightkick/yaks/c7/sightkick-c710.md) note).