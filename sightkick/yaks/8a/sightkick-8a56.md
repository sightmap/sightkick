---
id: sightkick-8a56
title: 'Return-shape legibility: agents shouldn''t have to guess list field names'
status: shorn
type: task
priority: 2
created: '2026-08-30T22:48:56Z'
parent: sightkick-9a2f
tags:
- generator
- eval
---

Atlas/ChatGPT run: list_results returns {ok,items:[...]}; the agent first guessed 'results'/'flights' and had to correct to 'items', costing a turn. Generic envelope field names are a legibility tax. Options: (a) name the list field after the entity (e.g. results/flights) driven by the manifest/view, (b) document the return shape in the tool description or an MCP outputSchema if the client honors it, (c) keep 'items' but add a one-line shape hint in the tool description. Decide + implement in the generator (IR Return + tool description). Measure via the agent-in-loop eval ([sightkick-bd79](/sightkick/yaks/bd/sightkick-bd79.md)): does the agent parse first-try without correction?

#### 2026-08-31T21:50:56Z

DONE: generator bakes a self-describing result hint into each tool description (read via getTools) — value returns name `value`; list returns name `items` + the per-row field keys. Agents parse first-try (fixes the Atlas guess-items pain). Committed 7a66612. Kept the uniform items/value envelope (generic-client friendly) rather than per-entity keys or a speculative outputSchema.