---
id: sightkick-fab6
title: 'Lint: a yield alias that shadows another capture'
status: dead
type: task
priority: 3
created: '2026-12-22T20:46:19Z'
parent: sightkick-ae5a
---

A signal can read both `$n` and `$m` and declare `yields: {n: $m}`. #64 made the driver and recognition resolve such aliases capture-first and consistently, but the declaration itself is confusing. Make a yield alias whose name shadows a different capture a lint error (or at least a warning).

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.

#### 2026-12-22T21:44:45Z

*yak-tidy-2212*

Duplicate of [sightkick-4d7f](/sightkick/yaks/4d/sightkick-4d7f.md): the move from the potemkin farm (potemkin-821f) ran twice. Keeping the earlier copy.

#### 2026-12-22T21:44:46Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead
