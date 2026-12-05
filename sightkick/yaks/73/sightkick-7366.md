---
id: sightkick-7366
title: Delete packages/extension + prune references
status: shorn
type: task
priority: 2
created: '2026-09-02T21:41:51Z'
parent: sightkick-144a
depends_on:
- sightkick-5dbc
tags:
- extension
---

Remove packages/extension entirely (background/bridge/corpus/match/popup.ts, build.mjs, corpora/*.ir.json + index.json, dist/). Prune references: the pnpm workspace entry, any root scripts, and docs that mention the sightkick extension (e.g. the e2e extension-loading doc - keep the overlay + inspector, drop the sightkick-extension entry from the NOTES load cmd). KEEP packages/runtime (now the whole payload) and vendor/webmcp-tool. Confirm runtime + eval-harness tests stay green after removal. Depends on the debug skill existing + verified.

#### 2026-09-03T00:30:07Z

DONE (commit 65e63ed prep + b3d928e cleanup, pushed). packages/extension fully removed (src, corpora, popup, manifest, build.mjs, tests); examples/jetblue removed; pnpm-lock no longer references the extension; runtime + eval tests green. References pruned across README/AGENTS/skill/NOTES/burrito-README + runtime comments degenericized (host-injection, not 'extension' — the DOM IR channel/installIrChannel kept as a legit host handoff). KEEP: packages/runtime (the payload) + vendor/webmcp-tool (the inspector drive-UI).