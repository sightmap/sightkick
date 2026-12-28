---
id: sightkick-de22
title: 'Offer each tool where it can start: offered: preconditions, settle, diff'
status: hairy
type: task
priority: 2
created: '2026-12-28T18:23:21Z'
parent: sightkick-dec9
depends_on:
- sightkick-2473
- sightkick-bacb
tags:
- webmcp
---

Register a tool while its `offered:` precondition holds (default: the route-anchored one from the signal's leading `{at:}`), evaluated after the page settles, changing only the tools that come or go ([sightkick-bacb](/sightkick/yaks/ba/sightkick-bacb.md)). Other leading states are call-time requirements. Pause for a design review with Joel the first time a tier-2 gate is wanted.
