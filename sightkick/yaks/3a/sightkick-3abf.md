---
id: sightkick-3abf
title: 'WebMCP again: sightkick tools an agent can call on a live app'
status: shaving
type: epic
priority: 2
created: '2026-12-23T15:15:50Z'
tags:
- webmcp
---

Bring sightkick's WebMCP path back into use, with Tack (potemkin `village/tack`) as the test app: first the existing tool layer (`.sightkick/` tools compiled to IR, run by the runtime on `document.modelContext`), then tools derived from signals, which needs WebMCP modelled as an environment (a tool can't span a document load).

State on 2026-12-23 (sightkick [1cf5e6c](commit:1cf5e6c)):

- `go test ./...`, `pnpm test` and `sightkick build` on every example pass.
- The runtime registers natively in Google Chrome 159: on the search demo, `sightmap browser mcp list` shows its tools and `mcp call search` / `list_results` drive the UI and return guidance. This needs sightmap#638, which fixes `mcp call` against current Chrome (arguments as an object) and turns WebMCP on in `sightmap browser start`.
- What is stale: `sightkick browser --webmcp` passes `--enable-features=WebMCPTesting`, which Chrome 159 ignores (the switch is `WebMCP`); the same name is in the `sightkick-debug` skill and the inspector's NOTES.md.

#### 2026-12-23T15:16:13Z

*yak-tidy-2212 · kind: move · from: hairy · to: shaving · child: sightkick-e049 · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-28T18:23:44Z

*yak-tidy-2212*

2026-12-24: signal-derived tools designed and split into slices under sightkick-dec9 (sightkick-2473, sightkick-73cc, sightkick-312b, sightkick-de22, sightkick-05e2, sightkick-79f1). Old tool layer to be removed; obviated sightkick-9456, 7f09, 8e33, d9b2; folded ceda into sightkick-73cc; slaughtered duplicate epic 2597.
