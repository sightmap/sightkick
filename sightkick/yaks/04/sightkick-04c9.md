---
id: sightkick-04c9
title: Keep the navigation log across a document replacement
status: dead
type: task
priority: 3
created: '2026-12-22T20:46:18Z'
parent: sightkick-ae5a
---

The history watcher keeps its log in a document-local array. The driver now drains it before every action (#54), but whatever the replacing action itself logs (a router push just before a link click replaces the page) is lost with the old document. Keep the log outside the document (session storage, or a binding that streams entries to the driver) and drain it in order across replacements.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.

#### 2026-12-22T21:44:47Z

*yak-tidy-2212*

Duplicate of [sightkick-fc49](/sightkick/yaks/fc/sightkick-fc49.md): the move from the potemkin farm (potemkin-821f) ran twice. Keeping the earlier copy.

#### 2026-12-22T21:44:48Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead
