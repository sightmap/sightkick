---
id: sightkick-dec9
title: Export performable signals as tool schemas, recognize-only ones as assertions
status: hairy
type: feature
priority: 3
created: '2026-12-14T20:42:31Z'
parent: sightkick-ae5a
depends_on:
- sightkick-147e
- sightkick-c60b
---

signals lint already computes, per environment, which signals invert (captures bound by caused events become parameters, by observed events results) and which are recognize-only. Export that as tool schemas (WebMCP / MCP / computer-use tools) so an agent or persona runner can call signals as tools. Proposed as 'sightkick tools export' in Clint's Doppelganger demo page (joel farm source 2026-12-14-e5ba82d3) and the potemkin demo deck's planned live slide (potemkin-67b2). Would let the older tools:/journeys: layer be generated from signals rather than hand-written.
