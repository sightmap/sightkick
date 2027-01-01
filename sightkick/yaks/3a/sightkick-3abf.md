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

2026-12-24: signal-derived tools designed and split into slices under [sightkick-dec9](/sightkick/yaks/de/sightkick-dec9.md) ([sightkick-2473](/sightkick/yaks/24/sightkick-2473.md), [sightkick-73cc](/sightkick/yaks/73/sightkick-73cc.md), [sightkick-312b](/sightkick/yaks/31/sightkick-312b.md), [sightkick-de22](/sightkick/yaks/de/sightkick-de22.md), [sightkick-05e2](/sightkick/yaks/05/sightkick-05e2.md), [sightkick-79f1](/sightkick/yaks/79/sightkick-79f1.md)). Old tool layer to be removed; obviated [sightkick-9456](/sightkick/yaks/94/sightkick-9456.md), 7f09, 8e33, d9b2; folded ceda into [sightkick-73cc](/sightkick/yaks/73/sightkick-73cc.md); slaughtered duplicate epic 2597.

#### 2027-01-01T22:02:29Z

*poppy-design*

Stock-take, 2027-01-01.

**Done:** native WebMCP on current Chrome; the runtime and IR ship in Tack's own build; signal tools (`tools:`, `offered:`, the envelope with done / not_done / unknown / already, gating diffed across SPA navigation); 18 of Tack's 20 tools are signal tools and were called through `sightmap browser mcp` in Chrome 159 and seen in ChatGPT desktop; `call --via webmcp` delegates to `mcp call`. In review: the driver's follow-up to sightmap's narrowed `expect` ([#87](https://github.com/sightmap/sightkick/pull/87)) and its reading of the daemon's navigation log ([#88](https://github.com/sightmap/sightkick/pull/88)).

**Not tested at all:** Tack's tools. `webmcp:check` only compares the committed IR and runtime with a fresh build; no check runs in the `webmcp` environment; the judge has no tool step; no planted bug touches a tool → [sightkick-b8fd](/sightkick/yaks/b8/sightkick-b8fd.md).

**Open, to finish the epic:**

- [sightkick-b8fd](/sightkick/yaks/b8/sightkick-b8fd.md): tools tested in Tack (p1).
- [sightkick-1978](/sightkick/yaks/19/sightkick-1978.md): `sightkick call` can't find signal tools.
- [sightkick-05e2](/sightkick/yaks/05/sightkick-05e2.md) and [sightkick-22ed](/sightkick/yaks/22/sightkick-22ed.md): `list_issues` and `read_issue_properties` are still hand-written because a signal can't yet return several fields per row; then delete `tools.yaml`. Tack also registers two plain tools of its own (`find_issues`, `open_issue`, `web-preact/src/webmcp.ts`): keep as a baseline or drop.
- [sightkick-312b](/sightkick/yaks/31/sightkick-312b.md): retry-safety hints and a better "went to" note.
- [sightkick-79f1](/sightkick/yaks/79/sightkick-79f1.md): remove the old tool layer (this also takes out `exec_actions` and `get_fragments`, which Tack still registers on every page, and `call --via cli`).
- [sightkick-c79c](/sightkick/yaks/c7/sightkick-c79c.md): annotations and a confirm gate. Tack has `delete_issue` and `archive_issue`, so a real harness will care.
- [sightkick-077b](/sightkick/yaks/07/sightkick-077b.md): what harnesses do with tools that navigate (`open_issue_from_list`, `create_project`); manual.
- [sightkick-f9f1](/sightkick/yaks/f9/sightkick-f9f1.md): where the live-browser dev surface lives (asked).

**Not needed for this epic:** the runtime bugs 0b48, a381, d408, b194 and abdb (step-tool click paths, none seen in Tack); 3a57 and b60e (runtime on sites that don't cooperate, a separate job from the dev panel); 680a, 3237, bd79, 3026 and 9fb8 (ideas and spikes).

#### 2027-01-01T22:02:40Z

*poppy-design*

Correction to the stock-take above: ChatGPT desktop was checked on the hand-written layer (2026-12-24). The signal tools have so far been called only through `sightmap browser mcp call` in Chrome 159; no harness has seen them yet. That belongs with [sightkick-077b](/sightkick/yaks/07/sightkick-077b.md).
