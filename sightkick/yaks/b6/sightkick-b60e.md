---
id: sightkick-b60e
title: Runtime — single artifact (direct or extension-injected, identical semantics)
status: hairy
type: epic
priority: 2
created: '2026-08-29T16:49:34Z'
tags:
- runtime
---

The compiled tool runtime as ONE artifact that runs two ways: standalone (site <script> / userscript) or mediated by the extension, chosen at boot by probing for an injected host bridge. Spine problem: carrying journey state across page navigations, since a WebMCP tool call dies with its document.

#### 2026-08-29T17:22:55Z

Runtime primitives (deep-query, sightmap property extraction, DOM actions) may be cribbed from webmcp/src/runtime/runtime.js as a head start, then reimplemented in-repo. No code dependency on sightmap.

#### 2026-08-30T18:48:47Z

Model change: no mediated executor / two-modes. The extension is ONLY a third-party injector; the injected script behaves identically to direct install. No background state, no journey executor.

#### 2026-09-01T00:19:43Z

Runtime substantially complete for first-light: single artifact, WebMCP-native registration + polyfill + client normalize, boot(direct|injected), SPA re-registration, guidance-in-returns, local-HTTPS demo, sightmap-browser verification - all shorn + live-verified. Remaining child [sightkick-3a57](/sightkick/yaks/3a/sightkick-3a57.md) (standalone exporter: userscript / site-owner <script>) is a SECONDARY artifact path, not on the first-light critical path (the extension is the center of gravity) -> deferring until post-demo. Eval (dd6d) promoted out to a solo top-level yak.