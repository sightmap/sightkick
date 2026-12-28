---
id: sightkick-7f09
title: 'Generator: accept a global component nested in a container by the DOM, as signals do'
status: dead
type: task
priority: 3
created: '2026-12-23T15:19:38Z'
parent: sightkick-3abf
tags:
- webmcp
---

A tool query like `IssueDetail IssueProperties PropertyChip[property=...]` warns `compile.query-descendant` ("PropertyChip is not a descendant of IssueProperties in the corpus; using a corpus-wide match") although the corpus means exactly that: PropertyChip is a global component that the description says sits in each PropertyRow. Signals accept the same query silently. The generator and the signals resolver should read descendant queries one way.

#### 2026-12-28T18:23:39Z

*yak-tidy-2212*

Obviated 2026-12-24: the hand-written tool layer is being removed (sightkick-79f1, decision 5 on sightkick-dec9); tools now come from signals. Anything still worth keeping is carried by sightkick-79f1 or the signal-tool slices under sightkick-dec9.

#### 2026-12-28T18:23:40Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead
