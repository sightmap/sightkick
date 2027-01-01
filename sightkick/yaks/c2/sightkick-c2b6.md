---
id: sightkick-c2b6
title: Atomic register-if-absent for the persisted history watcher (needs sightmap)
status: hairy
type: task
priority: 3
created: '2026-12-22T20:45:48Z'
parent: sightkick-ae5a
---

WatchHistory now probes the page for the watcher's marker variable before registering (#53), but two concurrent signals check runs can still both register; duplicates are harmless only because the script is idempotent. A register-if-absent operation on sightmap's browser inject (keyed by a stable id) would make it atomic. Needs a sightmap change first.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.

#### 2026-12-22T21:53:30Z

*yak-tidy-2212*

Would be obviated if sightmap records navigations in its daemon (asked on [sightmap-afb5](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/af/sightmap-afb5.md) in the sightmap farm; see [the boundary dok](/sightkick/doks/sightmap-boundary.md) section 3): sightkick would read that log and drop its injected watcher.

#### 2027-01-01T21:14:06Z

*poppy-design*

The driver reads the daemon's navigation log instead of its injected watcher: [sightkick#88](https://github.com/sightmap/sightkick/pull/88) (draft until sightmap 0.45.0 ships), on [sightmap#643](https://github.com/sightmap/sightmap/pull/643). The log is kept by the daemon from the moment it attached, across document replacements, and one read gives the record's starting page and position, so this gap closes with it. Shearing when #88 merges.
