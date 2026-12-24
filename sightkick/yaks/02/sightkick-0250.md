---
id: sightkick-0250
title: Ship the runtime and IR in an app's own build (Tack first)
status: shaving
type: task
priority: 2
created: '2026-12-23T15:16:06Z'
parent: sightkick-3abf
tags:
- webmcp
---

A real harness (ChatGPT, a user's own Chrome) cannot inject the runtime, so the app has to ship it: a build step that compiles the tool layer to IR and bundles it with the runtime, booted on load (on by default, as Joel asked). Relates to [sightkick-3a57](/sightkick/yaks/3a/sightkick-3a57.md) (standalone exporter: a userscript and a site-owner script).

#### 2026-12-24T03:21:15Z

*yak-tidy-2212 · kind: move · from: hairy · to: shaving · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving
