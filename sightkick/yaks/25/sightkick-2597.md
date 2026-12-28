---
id: sightkick-2597
title: 'WebMCP again: sightkick tools an agent can call on a live app'
status: hairy
type: epic
priority: 2
created: '2026-12-23T15:15:42Z'
tags:
- webmcp
---

Bring sightkick's WebMCP path back into use, with Tack (potemkin `village/tack`) as the test app: first the existing tool layer (`.sightkick/` tools compiled to IR, run by the runtime on `document.modelContext`), then tools derived from signals, which needs WebMCP modelled as an environment (a tool can't span a document load

#### 2026-12-28T18:23:42Z

*yak-tidy-2212*

Duplicate of sightkick-3abf (same title, created seconds apart, no children).
