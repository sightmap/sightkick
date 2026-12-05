---
id: sightkick-680a
title: 'Generic snapshot tool: the sightmap-annotated view as a WebMCP tool beside the authored tools'
status: hairy
type: idea
priority: 3
created: '2026-11-12T22:42:08Z'
tags:
- webmcp
- runtime
---

ui-sdk's bridge gives an agent three generic tools (`snapshot`, `query`, `act`) with no authoring. sightkick offers only authored tools plus the meta tools `get_fragments` and `exec_actions`.

sightmap already renders an annotated snapshot of the current view's components (what `sightmap browser snapshot` prints). Exposing that as a read-only WebMCP tool, with component names, properties and the tool each component belongs to, would give an agent the "read the page" half with no new authoring, and would cover pages whose tools are not written yet.

Questions: token cost of a snapshot vs ui-sdk's (it caps at 100 entries and says how many it left out); whether it belongs in the IR or only in the runtime; interaction with the tool-budget advice in the WebMCP explainer.
