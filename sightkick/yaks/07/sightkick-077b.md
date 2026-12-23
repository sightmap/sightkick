---
id: sightkick-077b
title: Re-check WebMCP across a page load in deployed harnesses
status: hairy
type: task
priority: 3
created: '2026-12-23T19:02:10Z'
parent: sightkick-3abf
tags:
- webmcp
every: P1M
wake: agent
---

WebMCP tools are modelled as `crosses_documents: none` because no deployed harness lets a call survive a document load ([the dok](/sightkick/doks/webmcp-environment.md), "Watching the target"). Each month: check webmcp#135 and Chrome's API updates page for continuation tokens or a Service Worker design, and whether ChatGPT, Claude or Chrome's agent changed; re-run `examples/webmcp-nav/` in whichever moved, and update the dok's table. If a harness now honours tokens or follows loads, ask Joel whether to add `crosses_documents: once` for it.
