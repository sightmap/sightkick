---
id: sightkick-dac5
title: Build-time verification that tool extractors resolve non-empty against a view's captured snapshot
status: shorn
type: idea
priority: 3
created: '2026-09-02T01:27:36Z'
tags:
- generator
- eval
---

The Comp.prop bug ([sightkick-b2a8](/sightkick/yaks/b2/sightkick-b2a8.md)) compiled to a structurally-valid IR whose extractors silently yielded '' at runtime — the generator can't catch that because it has no DOM at compile time. But sightmap DOES persist per-view captures (.snap + .snap.tree.json). Proposal: an optional generator/lint pass that, given a view's capture, evaluates each tool's compiled extractors (returns fields, value reads, predicate reads) against the captured tree and WARNS when a declared field resolves empty on every row — catching exactly this class of silent-empty bug at build time instead of only via live injection. Bridges sightkick (IR) + sightmap (captures). Would have caught the jetblue list_flights all-empty regression immediately.

#### 2026-09-02T03:09:37Z

DONE. Added opt-in 'sightkick build --verify': runs the sightmap matcher over each tool's view captures and warns verify.field-empty / verify.no-rows / verify.no-capture. Reuses the lib's property resolution (sees role-less text via the a3c7 offline fallback), so generator go.mod temporarily 'replace's the local sightmap checkout until text-parity releases. Unit tests (with/without text, no-rows, no-capture) green; live on jetblue --verify flags the list_flights/list_fares text fields empty on the pre-parity captures. Committed 15e43ec.