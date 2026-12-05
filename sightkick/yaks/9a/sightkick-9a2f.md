---
id: sightkick-9a2f
title: Offline generator (compiler)
status: shorn
type: epic
priority: 2
created: '2026-08-29T16:49:34Z'
tags:
- generator
---

Offline code generator: sightmap corpus + tools manifest -> compiled IR (JSON). Consumes @sightmap/sightmap for corpus loading and query/glob resolution; does NOT reimplement the loader. The IR feeds both the extension and a standalone exporter.

#### 2026-09-01T00:19:43Z

INITIAL COMPILER PASS COMPLETE. Delivered: Go generator consuming @sightmap/sightmap -> self-contained IR; one compquery form for every element ref (+ #N occurrence index); returns{value|list} with self-describing hints; per-tool idempotency guards; journeys -> compiled guidance graph; terse collect fields; compile-time diagnostics (unresolved refs w/ candidates, self-loop lint, param checks). Live-verified end-to-end on burrito. Remaining are standalone p3 ideas (moved to top-level): [sightkick-3237](/sightkick/yaks/32/sightkick-3237.md) multi-element actions, [sightkick-8e33](/sightkick/yaks/8e/sightkick-8e33.md) orphan-lint intent marker. Closing the epic.