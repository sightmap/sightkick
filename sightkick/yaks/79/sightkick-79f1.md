---
id: sightkick-79f1
title: Remove the old tool layer
status: hairy
type: task
priority: 2
created: '2026-12-28T18:23:21Z'
parent: sightkick-dec9
depends_on:
- sightkick-05e2
tags:
- webmcp
---

Once Tack runs on signal tools: delete the generator's tool/journey path, `ensure_view`, the fragments and the exec_actions/get_fragments meta tools, their IR fields and runtime code, the examples' tool layers, and rewrite the sightkick-authoring and sightkick-debug skills and README around `tools:`.
