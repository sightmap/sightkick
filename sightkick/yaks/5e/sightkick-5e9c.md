---
id: sightkick-5e9c
title: 'Flaky checks under load: sampler races the render after a response'
status: hairy
type: task
priority: 3
created: '2026-12-08T16:36:22Z'
parent: sightkick-ae5a
---

Seen across four threads: toggle-both-ways (ItemCount sampled at the old count after the response), clear-then-empty, filters, delete-removes-the-row and planted bug 6 each failed once and passed on rerun, all under load average ~20. Suspect the state sampler races the render after a response: a state element with no within: is read once (dok §13 'read once unless timed'). Find the cause; likely states that follow a response should wait (bounded) like the first state after a navigation. Prove with repeated runs under load.
