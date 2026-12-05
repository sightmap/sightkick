---
id: sightkick-77cf
title: 'Content bridge: inject the generated script (no host executor)'
status: shorn
type: task
priority: 2
created: '2026-08-29T16:51:07Z'
parent: sightkick-03cb
depends_on:
- sightkick-0e3b
tags:
- extension
---

Per-document content script: injects window.__sightkick_host (StateStore bridge to background) + the tool bundle before page scripts, registers the page-applicable tool subset on document.modelContext (+ shim), and reports {url, matchedView, readyComponents, nav events} to background. Depends on the boot contract and StateStore.

#### 2026-08-30T18:48:48Z

Reduced to: inject the generated IR+runtime into a third-party page; identical semantics to direct install. No StateStore/host/orchestrator.

#### 2026-08-30T20:54:15Z

DONE + live-verified. packages/extension/ MV3 injector: background SW (src/background.ts) injects globals (__sightkick_ir + __sightkick_host provenance) then the runtime IIFE bundle into the page MAIN world via chrome.scripting.executeScript on tabs.onUpdated 'complete'; idempotent (re-inject into a booted doc just .load()s, no double boot). Corpora seam (corpora/index.json + IRs copied from generator goldens at build; CorpusSource-shaped, atlas-ready per [sightkick-a879](/sightkick/yaks/a8/sightkick-a879.md)); enabled state in chrome.storage.local seeded from defaultEnabled. Minimal popup (list/enable/inject/show tools); full consent UI is [sightkick-518a](/sightkick/yaks/51/sightkick-518a.md). src/match.ts URL matcher + 5 unit tests. build.mjs assembles unpacked dist/ (rebuilds runtime first). Demo gained ?noboot gate so the search SPA acts as a third-party page. LIVE via sightmap browser --extensions: navigate /?noboot -> auto-inject -> mode 'injected', host flag set, tools ['search'] on / ; full flow search->/results (SPA re-register book/list_results/select_flight/set_sort)->select_flight f2->book=BK-F2 with DOM feedback = IDENTICAL to direct install; full-load /results re-injects fresh (MPA resilience). typecheck+tests green (runtime 21, extension 5).