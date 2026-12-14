---
id: sightkick-ffa4
title: 'Fullstory adapter: produce a sightkick capture from a recorded Fullstory session'
status: hairy
type: feature
priority: 3
created: '2026-12-14T20:43:01Z'
parent: sightkick-ae5a
---

Natural experiments (sightkick-38e9) judge checks over captures in sightkick's format (docs/capture-format.md: events plus a complete state timeline with coverage intervals). Today only sightmap browser watch recordings produce one. Recognition over real sessions, which Doppelganger personas assume (joel farm /doks/topics/doppelganger.md), needs an adapter from a Fullstory session's DOM stream plus a sightmap corpus to that format, honest about coverage (states the stream can't show are unobserved, never guessed). Storage and history states are not visible to a Fullstory capture either.
