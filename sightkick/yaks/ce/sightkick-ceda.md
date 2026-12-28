---
id: sightkick-ceda
title: 'Generator and runtime: read dom.state properties and match != in tool queries'
status: dead
type: task
priority: 2
created: '2026-12-24T03:21:16Z'
parent: sightkick-3abf
tags:
- webmcp
---

Two corpus features the tool layer refuses that signals accept, both hit by Tack's tool layer: an extract `{from: dom.state, path: disabled}` (also `checked`, `selected`, `expanded`, `focused`: SEP-0013 and SEP-0028) fails the build with `compile.extract-unsupported`, and a query predicate `!=` (compquery has had it since sightmap #630) fails with `compile.query-op`. So a tool can't wait for `CommentSubmit[disabled=false]` or `PropertyChip[empty!=true]`. Add a dom.state extractor kind to the IR and runtime, and `!=` (and the orderings) to runtime predicate matching, as the signals resolver reads them.

#### 2026-12-28T18:23:37Z

*yak-tidy-2212*

Folded into sightkick-73cc (compile signals into IR): the generator half goes away with the old tool layer (sightkick-79f1); the runtime half (dom.state reads, `!=`) is needed by compiled signals.

#### 2026-12-28T18:23:38Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead
