---
id: sightkick-0bc5
title: 'Standalone runtime slice: live executor + boot(standalone) + registration'
status: shorn
type: task
priority: 1
created: '2026-08-29T19:00:31Z'
parent: sightkick-b60e
tags:
- runtime
---

packages/runtime (TS). IR types mirror the Go IR contract. Live executor walks steps (fill/click/waitFor/collect/navigate) against real DOM: shadow-piercing query + locator fallback, where-filtering, SEP-0010 extractors, {{param}} interpolation. Boot standalone branch (no __sightkick_host) exposes window.__sightkick.call + provisional document.modelContext registration. esbuild IIFE bundle. happy-dom vitest against a shared tiny todo fixture + a manual demo/todo.html. Single-page only; cross-page journeys later.

#### 2026-08-29T19:06:25Z

DONE. packages/runtime (TS): ir.ts mirrors Go IR; dom.ts (shadow-piercing deepQueryAll, locator fallback, SEP-0010 extractors, framework-safe setNativeValue, {{param}} interpolate); executor.ts (runTool: fill/click/waitFor/collect/navigate, where-filtering, ensure_view verify via routeMatches, returns); boot.ts (detectMode via __sightkick_host; window.__sightkick.call driver; provisional document.modelContext registration pending spikes). esbuild -> dist/sightkick-runtime.js (8.3kb IIFE) + demo/todo.html self-contained manual demo. 11 vitest tests (happy-dom) drive a shared todo fixture with the generator's GOLDEN IR (covers the whole pipeline across the firewall). typecheck clean. Single-page only; navigate/cross-page deferred to journeys.