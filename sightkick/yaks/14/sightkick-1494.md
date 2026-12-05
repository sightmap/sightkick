---
id: sightkick-1494
title: 'DECIDE generator strategy: consume/extend Chip''s Go IR vs build a JS compiler'
status: shorn
type: decision
priority: 1
created: '2026-08-29T17:01:49Z'
parent: sightkick-9a2f
tags:
- generator
---

After sightmap PR #293 there is NO importable JS corpus loader: the JS generator (corpus.js/compile.js) was deleted; the canonical loader is Go (go/webmcp) and the npm package wraps the Go binary. So sk-1's original assumption (import @sightmap/sightmap JS loader) is void. Fork: (a) LEADING - treat 'sightmap webmcp generate' as our offline compiler and consume/EXTEND its IR (shell out or vendor the binary), spending sightkick's effort on the runtime state machine + extension, not re-deriving the generator; (b) build our own JS/TS compiler over a reimplemented loader (rejected earlier); (c) upstream a JS corpus API. Decide before sk-1.3/1.2. Their IR is built for a page-scoped api/fetch/live runtime with reject-only require_view; ours needs ensure_view, fragments, journeys, and StateStore hooks - so 'extend the IR' likely means an upstream IR addition or a post-process pass. Runtime primitives (deep-query, extraction, actions) can be reused from webmcp/src/runtime/runtime.js rather than greenfielded.

#### 2026-08-29T17:22:55Z

DECISION (Joel): crib from Chip's impl (webmcp.tools.yaml, IR shape, runtime.js primitives) as inspiration + starting point, but do NOT pull it in or depend on the sightmap repo/binary. Build sightkick entirely OUTSIDE sightmap repo/spec-proper as a pure SPEC-LEVEL consumer that references sightmap constructs and consumes published corpora (local/atlas). Rationale: stay unshackled from upstream release cadence + spec constraints; prove sightmap is a good substrate for 3rd-party consumers. Drift mitigation: use the spec's conformance fixtures (data, not code) as the test oracle + pin a spec version. Accepted tradeoff: we own a 3rd impl of the corpus reader/matcher.

#### 2026-08-29T18:48:38Z

REVERSED: earlier locked build-a-TS-compiler on a false premise (that reuse meant an npm/JS lib). go/sightmap is a purpose-built reusable Go leaf lib (Load -> ref-expanded+flattened Corpus; ComponentDef.Selectors are compound locators; Validate/Lint/MatchRoute). New direction: generator is Go, consuming github.com/sightmap/sightmap/go @ v0.28.0. IR firewall keeps runtime/extension TS. No in-browser compile ever.