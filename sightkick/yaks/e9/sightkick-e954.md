---
id: sightkick-e954
title: Site-spanning MCP endpoint (stable superset to agent)
status: dead
type: task
priority: 2
created: '2026-08-29T16:51:07Z'
parent: sightkick-03cb
depends_on:
- sightkick-7fde
tags:
- extension
---

Expose the whole site-spanning tool catalog to an external agent from the background (native messaging / local MCP server), so tools are callable regardless of current page and the orchestrator handles getting there. The robust answer to fragile per-page dynamic tool lists. Depends on the tool-list-behavior spike.
