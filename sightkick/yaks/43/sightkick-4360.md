---
id: sightkick-4360
title: 'Feature: sightkick compiler emits a host-routed actuation step from the sightmap flag'
status: dead
type: feature
priority: 5
created: '2026-09-02T14:03:16Z'
parent: sightkick-6696
depends_on:
- sightkick-7cdb
tags:
- runtime
---

Teach the tools compiler to read the sightmap actuation flag and, for flagged (component x operation) steps, emit a step whose actuation is routed to the host/extension rather than in-page. Default steps stay main-world. Depends on the annotation design.
