---
id: sightkick-8871
title: 'Recognition: bind descendants to the matched ancestor node, not its captured values'
status: dead
type: task
priority: 3
created: '2026-12-22T20:46:17Z'
parent: sightkick-ae5a
---

When ancestors share captured values, a descendant search constrained only by those values can bind under the wrong ancestor, so the earliest match in document order may not win (review on #57; declined in the stack and documented). Enumerate complete matches in document order with their ancestor bindings, or scope each recursive lookup to the concrete ancestor node. Builds on the ancestor-field reads (sightmap `Component.property`, #72).

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.

#### 2026-12-22T21:44:43Z

*yak-tidy-2212*

Duplicate of [sightkick-13e0](/sightkick/yaks/13/sightkick-13e0.md): the move from the potemkin farm (potemkin-821f) ran twice. Keeping the earlier copy.

#### 2026-12-22T21:44:43Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead
