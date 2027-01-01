---
id: sightkick-fc49
title: Keep the navigation log across a document replacement
status: shaving
type: task
priority: 3
created: '2026-12-22T20:45:48Z'
parent: sightkick-ae5a
---

The history watcher keeps its log in a document-local array. The driver now drains it before every action (#54), but whatever the replacing action itself logs (a router push just before a link click replaces the page) is lost with the old document. Keep the log outside the document (session storage, or a binding that streams entries to the driver) and drain it in order across replacements.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.

#### 2026-12-22T21:53:29Z

*yak-tidy-2212*

Would be obviated if sightmap records navigations in its daemon (asked on [sightmap-afb5](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/af/sightmap-afb5.md) in the sightmap farm; see [the boundary dok](/sightkick/doks/sightmap-boundary.md) section 3): sightkick would read that log and drop its injected watcher.

#### 2027-01-01T21:14:04Z

*poppy-design · kind: move · from: hairy · to: shaving*

moved: hairy -> shaving

#### 2027-01-01T21:14:05Z

*poppy-design*

The driver reads the daemon's navigation log instead of its injected watcher: [sightkick#88](https://github.com/sightmap/sightkick/pull/88) (draft until sightmap 0.45.0 ships), on [sightmap#643](https://github.com/sightmap/sightmap/pull/643). The log is kept by the daemon from the moment it attached, across document replacements, and one read gives the record's starting page and position, so this gap closes with it. Shearing when #88 merges.
