---
id: sightkick-c79c
title: 'Tool annotations and a confirm gate: map tools: hints onto WebMCP annotations'
status: hairy
type: idea
priority: 3
created: '2026-11-12T22:42:07Z'
tags:
- webmcp
- generator
---

Found while comparing with Vercel's ui-sdk agent bridge.

ui-sdk's `registerTools` marks its read tools `readOnlyHint: true`, marks every tool `untrustedContentHint: true`, requires an `allow` callback, lets markup say "a person must press this" (`data-agent-confirm`) and redacts password-like values. WebMCP defines `annotations` on a tool.

sightkick's runtime registers tools with only name, description, input schema and `execute`; a grep of `packages/runtime/src` and the generator found no annotations, confirm or redaction.

Ideas to weigh:

- Derive `readOnlyHint` for tools that have `returns` but no `steps` (`list_todos`).
- A tool-layer field for destructive or irreversible tools (`clear_completed`, `place_order`), exposed as an annotation and optionally as a confirm gate before `execute` runs.
- Use sightmap's `privacy: block|mask|unmask` (spec/v1) to redact `returns` values, so a tool never hands an agent what capture would mask.
- `untrustedContentHint` on tools whose returns are page text.

Open: does the WebMCP client honour annotations yet (ChatGPT Desktop, Chrome origin trial)? Check before building.

#### 2026-12-28T18:23:43Z

*yak-tidy-2212*

Retargeted 2026-12-24: hints now live on `tools:` definitions ([sightkick-dec9](/sightkick/yaks/de/sightkick-dec9.md)), e.g. not-safe-to-retry and consequential; map them onto WebMCP annotations (readOnlyHint, consequentialHint/confirm). Relates to the result envelope, [sightkick-312b](/sightkick/yaks/31/sightkick-312b.md).
