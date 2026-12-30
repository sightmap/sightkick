---
id: sightkick-0250
title: Ship the runtime and IR in an app's own build (Tack first)
status: shorn
type: task
priority: 2
created: '2026-12-23T15:16:06Z'
parent: sightkick-3abf
tags:
- webmcp
prs:
- https://github.com/fullstorydev/potemkin/pull/23
---

A real harness (ChatGPT, a user's own Chrome) cannot inject the runtime, so the app has to ship it: a build step that compiles the tool layer to IR and bundles it with the runtime, booted on load (on by default, as Joel asked). Relates to [sightkick-3a57](/sightkick/yaks/3a/sightkick-3a57.md) (standalone exporter: a userscript and a site-owner script).

#### 2026-12-24T03:21:15Z

*yak-tidy-2212 · kind: move · from: hairy · to: shaving · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-24T03:28:36Z

*yak-tidy-2212*

Tack ships the runtime (potemkin#23, commit 4c0ef6db).

- `npm run webmcp -- tack` compiles `.sightkick/tools.yaml` into `clients/web-preact/src/sightkick/{ir.json,runtime.js}`, generated and committed; `webmcp:check` reports drift.
- `src/webmcp.ts` sets `window.__sightkick_ir` and loads the bundle with a script tag, on browsers with native WebMCP only, so no polyfill lands on a page that has none.
- Verified in Chrome 159 through `sightmap browser mcp`: six tools across two screens, re-registered on the route change; guards, guidance and pickers all work; no console errors.
- Judge: 560/560, 219/219, gallery pass, typecheck clean.

Found on the way:

- the runtime couldn't click an icon-only button (sightmap/sightkick#80)
- the generator refuses `dom.state` extracts and `!=` ([sightkick-ceda](/sightkick/yaks/ce/sightkick-ceda.md))

Left before shearing: the runtime bundle in Tack is built from #80's branch, so regenerate it once #80 lands; and a userscript or site-owner exporter ([sightkick-3a57](/sightkick/yaks/3a/sightkick-3a57.md)) is still open.

#### 2026-12-30T00:01:50Z

*yak-tidy-2212*

Done: Tack ships the runtime and IR through npm run webmcp (potemkin#23), now carrying signal tools (potemkin#25-27).

#### 2026-12-30T00:01:51Z

*yak-tidy-2212 · kind: move · from: shaving · to: shorn · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
