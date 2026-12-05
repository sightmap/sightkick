---
id: sightkick-4b27
title: 'Spike: WebMCP-native trusted execution — what does the browser''s tool executor actuate with?'
status: dead
type: spike
priority: 5
created: '2026-09-02T14:03:17Z'
parent: sightkick-6696
tags:
- webmcp
---

We already run the WebMCP 'for testing' build (ModelContextTesting + DevToolsWebMCPSupport). Probe whether the browser's NATIVE WebMCP tool executor actuates tool actions with UA-level trust (no chrome.debugger banner). If so it could moot the extension round-trip for the WebMCP-tool path specifically (e.g. Gemini's search_flights), even if not for arbitrary selector actuation. Independent of the annotation track.
