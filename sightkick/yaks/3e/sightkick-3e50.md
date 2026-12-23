---
id: sightkick-3e50
title: sightkick call --via webmcp can't drive a native document.modelContext
status: hairy
type: bug
priority: 2
created: '2026-09-09T01:53:33Z'
parent: sightkick-3abf
tags:
- runtime
- generator
source: https://github.com/sightmap/sightkick/issues/25
---

sightkick call --via webmcp sends the polyfill's bare {name,args} call shape, which a NATIVE document.modelContext (a --webmcp / blink-flags session) rejects with 'Failed to parse input arguments' -> the CLI can't drive tools on a WebMCP-native page. The sightkick-debug skill claims 'sightkick call handles both surfaces', so this is a real gap. Native executeTool wants the full RegisteredTool from getTools() + its own arg serialization and returns a stringified CallToolResult envelope; the runtime's own window.__sightkick.call(name,args) works (drives the tool directly, bypassing document.modelContext). Fix: when document.modelContext is native (runtime tracks window.__sightkick.polyfilled), --via webmcp should call executeTool with native arg serialization and unwrap the stringified envelope. Surfaced validating SEP-0013 raw_text end-to-end on jetblue.com (runtime path itself verified via window.__sightkick.call). Upstream: sightmap/sightkick#25.
