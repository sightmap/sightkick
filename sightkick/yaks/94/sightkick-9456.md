---
id: sightkick-9456
title: 'Runtime: register exec_actions and get_fragments only when asked'
status: hairy
type: task
priority: 3
created: '2026-12-23T15:19:39Z'
parent: sightkick-3abf
tags:
- webmcp
---

Every page with the runtime registers two meta tools (`exec_actions`, `get_fragments`) beside the authored ones, with long descriptions. WebMCP guidance asks for a small tool budget, and on Tack they are a third of the list. Make them opt-in (an IR or boot option) and decide whether they still earn their place.
