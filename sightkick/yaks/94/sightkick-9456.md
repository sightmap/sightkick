---
id: sightkick-9456
title: 'Runtime: register exec_actions and get_fragments only when asked'
status: dead
type: task
priority: 3
created: '2026-12-23T15:19:39Z'
parent: sightkick-3abf
tags:
- webmcp
---

Every page with the runtime registers two meta tools (`exec_actions`, `get_fragments`) beside the authored ones, with long descriptions. WebMCP guidance asks for a small tool budget, and on Tack they are a third of the list. Make them opt-in (an IR or boot option) and decide whether they still earn their place.

#### 2026-12-28T18:23:38Z

*yak-tidy-2212*

Obviated 2026-12-24: the hand-written tool layer is being removed (sightkick-79f1, decision 5 on sightkick-dec9); tools now come from signals. Anything still worth keeping is carried by sightkick-79f1 or the signal-tool slices under sightkick-dec9.

#### 2026-12-28T18:23:39Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead
