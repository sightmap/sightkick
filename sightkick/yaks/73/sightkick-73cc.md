---
id: sightkick-73cc
title: Compile an exported signal into IR the runtime runs, parameters bound at call time
status: shorn
type: feature
priority: 2
created: '2026-12-28T18:23:20Z'
parent: sightkick-dec9
depends_on:
- sightkick-2473
tags:
- webmcp
---

Compile a tool's signal (its derived procedure) into the IR with parameters and exposed reads left symbolic, filled in when the tool is called. Runtime needs: timed waits on states (`within:`, `negate`, `hold`), observing requests (wrap fetch/XHR and match the corpus requests compiled into the IR) for `response:` steps and results, reads bound from states, reading dom.state properties and `!=` (from [sightkick-ceda](/sightkick/yaks/ce/sightkick-ceda.md)). Cut at a document load: answer first, then act.

#### 2026-12-28T21:39:35Z

*yak-tidy-2212*

Built on sightmap/sightkick#82 (stacked on #81): toolgen.go compiles each signal tool to an IR procedure; runtime procedure.ts/network.ts/expr.ts run it. Covers acts, binding states, at/navigate with URL props, request/response, appear/vanish, where:, list states, without: over requests. Tack: 388 of 413 webmcp-performable signals compile; refused: history states, click at a point, without: over appear/navigate, one: chosen by a parameter (follow-ups).

#### 2026-12-29T23:37:42Z

*yak-tidy-2212 · kind: move · from: hairy · to: shorn · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn
