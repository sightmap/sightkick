---
id: sightkick-b8fd
title: 'Tools are tested in Tack: each registered WebMCP tool is called through the page and judged by a check'
status: hairy
type: feature
priority: 1
created: '2027-01-01T22:01:59Z'
parent: sightkick-3abf
tags:
- webmcp
- eval
---

Nothing tests Tack's tools today. `npm run webmcp:check` only compares the committed IR and runtime with a fresh build; no check runs in the `webmcp` environment; the judge has no tool step; no planted bug touches a tool. The signals the tools wrap are checked (through `test-cli`), but the wrapper, its gating and its result envelope are not. A tool can be stale, mis-gated or broken by the app and the judge stays green.

Shape (to settle, see the ask on this yak once the first slice shows what the notation needs):

- A drive kind `tool: NAME, with: {…}` performed through the page's registered WebMCP tool (`sightmap browser mcp call`, the path a harness takes), in an environment that extends `test-cli` (so the precondition is established as it is for any check) and adds the cause `tool`. The `expect:` is judged as for any check: the end state, the request the wrapped signal sends.
- Per tool, generated from the IR and the signal, so that a new tool is covered without writing anything: registered on its offered route and not off it; input schema equal to the IR's; a first call answers `done` with the declared values; a second answers `already` where the end state holds; a call with a missing or impossible argument answers `not_done` and changes nothing.
- Example arguments come from the seeds: a `tools:` entry gains `examples:` (or the check names them).
- Wire it into Tack's judge and `npm test` (`webmcp:check` too), and plant bugs that break a tool (a route gate, a renamed parameter, an IR out of date with the corpus) to show the checks catch them.
