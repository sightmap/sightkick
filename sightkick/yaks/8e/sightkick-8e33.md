---
id: sightkick-8e33
title: 'Guidance lint: orphan-tool coverage behind an intent marker (or --strict)'
status: dead
type: task
priority: 3
created: '2026-08-31T21:50:57Z'
tags:
- generator
- eval
---

Deferred from 9206: warn on tools in no journey, but only once intentional standalones can be marked (e.g. a per-tool 'standalone: true' or an entrypoint/leaf concept), or gate it behind a --strict build flag. Today it false-positives on set_sort/set_field/clear_completed.

#### 2026-12-28T18:23:40Z

*yak-tidy-2212*

Obviated 2026-12-24: the hand-written tool layer is being removed (sightkick-79f1, decision 5 on sightkick-dec9); tools now come from signals. Anything still worth keeping is carried by sightkick-79f1 or the signal-tool slices under sightkick-dec9.

#### 2026-12-28T18:23:40Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead
