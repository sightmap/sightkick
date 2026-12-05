---
id: sightkick-7cdb
title: 'Decision: sightmap annotation for in-process-undrivable interactions (component x operation)'
status: dead
type: decision
priority: 5
created: '2026-09-02T14:03:16Z'
parent: sightkick-6696
depends_on:
- sightkick-5325
tags:
- runtime
---

Design the sightmap spec addition: a per-(component x operation) actuation flag (e.g. actuation: {click: trusted} / {fill: trusted}), values roughly main (default) | trusted (needs host CDP input) | direct-only (first-party inside-out handler). Durable widget property, reusable across tools + session-review, and the source for the punchlist. NOTE: the actual spec/schema change lands in the sightmap repo (separate 'sightmap' herd) — create/track that yak there at execution time; this decision yak owns the design. Include first-party remedy guidance (inside-out actuation vs UI fix).
