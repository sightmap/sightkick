---
id: sightkick-7875
title: Unpin sightkick from sightmap v0.32; build against the current corpus format
status: hairy
type: task
priority: 3
created: '2026-12-07T19:14:20Z'
parent: sightkick-ae5a
---

sightkick's generator pins github.com/sightmap/sightmap/go v0.32.0; sightmap is at v0.40.0. The persona demo had to write its corpus in deprecated extract forms because of it. Bump, fix what breaks, keep golden-IR tests passing. Everything later in sightkick-ae5a needs the current format.
