---
id: sightkick-dec9
title: Export performable signals as tool schemas, recognize-only ones as assertions
status: hairy
type: feature
priority: 3
created: '2026-12-14T20:42:31Z'
parent: sightkick-3abf
depends_on:
- sightkick-147e
- sightkick-c60b
---

signals lint already computes, per environment, which signals invert (captures bound by caused events become parameters, by observed events results) and which are recognize-only. Export that as tool schemas (WebMCP / MCP / computer-use tools) so an agent or persona runner can call signals as tools. Proposed as 'sightkick tools export' in Clint's Doppelganger demo page (joel farm source 2026-12-14-e5ba82d3) and the potemkin demo deck's planned live slide (potemkin-67b2). Would let the older tools:/journeys: layer be generated from signals rather than hand-written.

#### 2026-12-24T13:54:18Z

*yak-tidy-2212*

Picking this up as the next step of the WebMCP epic (Joel, 2026-12-24), now that Tack runs the hand-written tool layer end to end in ChatGPT.

What a dry run shows: with a `webmcp` environment added to a copy of Tack's `environments.yaml` (`causes: [click, hover, focus, blur, input, key, submit]`, `observes:` as test-cli without history and storage), lint is clean. The signals already say what a tool needs:

- `SetProperty(property) → {property (param), label (read)}`
- `PostComment(text) → {text (param), id (result)}`

One wrinkle: `label` is a read (the policy picks the first unchecked option), so the value to set isn't a parameter. A call can supply a read ("a call carries reads back"), so a tool can expose reads as optional parameters that constrain the pick.

Plan, as slices:

1. `webmcp` environment, and an exports list choosing which signals become tools (with descriptions).
2. Compile an exported signal's inverted plan into IR, with symbolic parameters, so the runtime runs it in the page. New runtime pieces: timed waits on states (`within:`), request observation (wrap `fetch`/XHR, match corpus requests compiled into the IR) for `response:` conditions and results, and reads bound from states.
3. Cut at document loads (`crosses_documents: none`, `documents: single`): answer, then act.
4. Register a tool on pages where it can start (its leading `{at: View}` and gating states), which replaces `ensure_view`.
5. Tack's tools from signals; retire its `tools.yaml`; deprecate the tool layer.
