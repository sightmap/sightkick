---
id: sightkick-1263
title: Consume @sightmap/sightmap corpus loader (do not reimplement)
status: shorn
type: decision
priority: 2
created: '2026-08-29T16:50:24Z'
parent: sightkick-9a2f
depends_on:
- sightkick-1494
tags:
- generator
---

Depend on @sightmap/sightmap (pinned, vendored) for corpus loading, ref expansion, component/query resolution, and route globs. Do NOT grow a third parser (the prior branch reimplemented the Go loader in JS and kept a byte-identical port). Deliverable: the reuse boundary + the list of helpers upstream must expose for the browser runtime.

#### 2026-08-29T17:01:57Z

Superseded-in-part by [sightkick-1494](/sightkick/yaks/14/sightkick-1494.md): PR #293 removed the JS loader, so 'consume @sightmap/sightmap loader' now likely means consuming the Go generator's IR (or shelling out to 'sightmap webmcp generate'), not importing a JS API. Resolve [sightkick-1494](/sightkick/yaks/14/sightkick-1494.md) first.

#### 2026-08-29T17:22:55Z

Reframed by [sightkick-1494](/sightkick/yaks/14/sightkick-1494.md): build a minimal, sightkick-OWNED corpus reader cribbed from Chip's Go loader + the spec. Reference sightmap at the SPEC level only; no dependency on the sightmap repo/binary/npm. Oracle = spec conformance fixtures (imported as data); pin a spec version. (Title now slightly stale: this is 'implement a spec-faithful reader', not 'consume the loader'.)

#### 2026-08-29T17:41:07Z

Implemented as a sightkick-OWNED spec-faithful reader (packages/generator/src/corpus): multi-file merge, global/view-scoped components, $ref deep-restamp, route precedence (literal>param/star>globstar), property extract grammar. Oracle = vendored conformance fixtures 001-011 @ spec 4c2d4ca (18 cases green). No dependency on sightmap repo/binary/npm. Requests modeled for optional api flow.

#### 2026-08-29T18:48:43Z

REVERSED with [sightkick-1494](/sightkick/yaks/14/sightkick-1494.md): do NOT own a corpus reader. Consume go/sightmap Load() directly. The TS reader (packages/generator/src/corpus) is being deleted.