---
id: sightkick-144a
title: Retire the sightkick extension -> eval-injection debug workflow
status: shorn
type: task
priority: 2
created: '2026-09-02T21:41:35Z'
tags:
- extension
- runtime
- eval
---

Pivot: the extension shrank to a script injector (SW coordinator dropped) used only to debug generated WebMCP scripts. PROVEN we don't need it: 'sightmap browser eval' injects the 19KB runtime bundle, then window.__sightkick.load(ir) registers the view-scoped tools on document.modelContext (getTools returns them), readable by the vendored WebMCP inspector or the agent. This retires packages/extension (bundled corpora + popup 'add compiled IR' affordance + MV3 injector) and dodges local-fs / public-URL hosting. Keep packages/runtime (the payload) + vendor/webmcp-tool (the Gemini drive-UI). Tradeoff: eval-inject is per-document (SPAs persist via runtime re-registration; MPA re-inject per nav); a persistent CDP inject in the sightmap CLI removes even that (separate sightmap-repo yak).

#### 2026-09-03T00:30:29Z

SHORN. Extension retired: packages/extension deleted (7366), eval-injection debug skill shipped + validated (5dbc). Runtime is now the whole payload; injection via 'sightmap browser eval'. Residual optional nicety d093 (rebase eval harness onto eval-injection) left open as a standalone p3 — no longer gates anything.