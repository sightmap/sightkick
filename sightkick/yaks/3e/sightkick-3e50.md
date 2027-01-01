---
id: sightkick-3e50
title: sightkick call --via webmcp can't drive a native document.modelContext
status: shorn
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

#### 2027-01-01T22:02:29Z

*poppy-design*

Not reproducible on current builds. `--via webmcp` delegates to `sightmap browser mcp call --json` ([sightkick-7d64](/sightkick/yaks/7d/sightkick-7d64.md), merged 2026-09-03), which calls native tools with an object and falls back to the page for polyfills. Checked 2027-01-01 against Tack in Chrome 159 with native `document.modelContext`: `sightkick call tack list_issues --via webmcp` returned the list. What `call` still can't do is find a *signal* tool by name; that is [sightkick-1978](/sightkick/yaks/19/sightkick-1978.md).

#### 2027-01-01T22:02:29Z

*poppy-design · kind: move · from: hairy · to: shorn*

moved: hairy -> shorn

#### 2027-01-01T22:02:29Z

*poppy-design · kind: change · section: none*

No user-facing change.
