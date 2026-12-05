---
id: sightkick-d5e6
title: Compile manifest+corpus -> IR (JSON), not baked bundles
status: shorn
type: decision
priority: 1
created: '2026-08-29T16:50:24Z'
parent: sightkick-9a2f
depends_on:
- sightkick-fb69
- sightkick-1263
- sightkick-1494
tags:
- generator
---

Resolve the manifest against the corpus at generate time into a self-contained IR: inline selector chains, property extractors, view routes. Compile-time errors on unresolved refs with candidate lists (keep the good part of the prior design). Primary artifact is the IR (consumed by extension + exporter), NOT three pre-baked bundles.

#### 2026-08-29T17:41:07Z

Implemented: manifest+corpus -> self-contained IR (packages/generator/src/ir). Refs resolved to descendant-chain locators (leaf alternatives kept as multiple locators); where/extract resolved to DOM extractors; compile-time errors with candidate lists on unresolved component/view/param refs. Primary artifact is IR JSON (no baked bundles). Leave hairy until runtime consumes it.

#### 2026-08-29T18:48:44Z

Still valid (IR-first, resolved refs, compile errors w/ candidates) but implemented in Go now. IR JSON shape carries over 1:1; add a JSON Schema for the TS runtime.

#### 2026-08-30T18:48:58Z

IR now carries: atomic tools (w/ rich returns + guards) + a compiled guidance graph (per-view/per-tool next-step + look-ahead breadcrumbs). NO executor/stage IR. Runtime appends guidance to tool responses.

#### 2026-08-31T21:51:23Z

RECONCILED + closing. Fully realized: the Go generator resolves manifest+corpus into a self-contained IR (compquery paths -> {locators,preds}; returns -> extractors; view routes), with compile-time errors + candidate lists on unresolved component/view/param refs, and a compiled guidance graph. IR JSON is the single artifact consumed by the runtime + extension (no baked bundles, no executor/stage IR). Goldens + JSON-mirrored TS types (ir.ts) in place. Decision delivered.