---
id: sightkick-20cd
title: Atomic register-if-absent for the persisted history watcher (needs sightmap)
status: hairy
type: task
priority: 3
created: '2026-12-22T20:46:18Z'
parent: sightkick-ae5a
---

`WatchHistory` now probes the page for the watcher's marker variable before registering (#53), but two concurrent `signals check` runs can still both register; duplicates are harmless only because the script is idempotent. A register-if-absent operation on sightmap's `browser inject` (keyed by a stable id) would make it atomic. Needs a sightmap change first.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.
