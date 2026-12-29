---
id: sightkick-312b
title: 'Tool result envelope: outcomes, picked values, already-done, found-vs-expected errors'
status: hairy
type: feature
priority: 2
created: '2026-12-28T18:23:21Z'
parent: sightkick-dec9
depends_on:
- sightkick-73cc
tags:
- webmcp
---

Results per the design on [sightkick-dec9](/sightkick/yaks/de/sightkick-dec9.md): done / not done / unknown; every picked value reported; end-state pre-check answering "already done"; constraint failures naming what was found (options on offer, "not on this screen"); retry-safety from the tool definition; tools that came or went because of the call. Expect iteration: evaluate with ChatGPT on Tack and adjust.

#### 2026-12-28T21:39:36Z

*yak-tidy-2212*

First cut on #82: outcome done/not_done/unknown (a confirmed write then a failed check is done, with what didn't hold), values supplied or chosen, failed {step, want, saw} with saw listing what the page showed (components by corpus name), tools {added, removed}. Not yet: an already-done pre-check, retry-safety hints, tidying up after a failure (a picker or palette the tool opened stays open).

#### 2026-12-29T23:37:41Z

*yak-tidy-2212*

Merged in #84/#85/#86: already (end state holds: nothing done), requires:, Escape tidy-up after a failed call with nothing written (after the settle, so debounced saves aren't discarded). Still open: retry-safety hints on tool definitions; a nicer 'went to' note when a call moves the page.
