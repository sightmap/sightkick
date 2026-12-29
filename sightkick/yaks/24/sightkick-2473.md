---
id: sightkick-2473
title: 'tools: section and offers: tools, with lint'
status: shorn
type: task
priority: 2
created: '2026-12-28T18:23:20Z'
parent: sightkick-dec9
tags:
- webmcp
---

Parse a top-level `tools:` section (name, signal, description, exposed reads with required/optional and descriptions, `offered:`, retry-safety hint, optional `env:`) and an environment field `offers: tools`. Lint: the signal exists and is performable in every offering environment; listed reads exist; `offered:` names a precondition; warn when that precondition is not route-anchored (tier 2 needs a design review with Joel the first time). Add a `webmcp` environment to Tack.

#### 2026-12-28T19:34:12Z

*yak-tidy-2212 · kind: move · from: hairy · to: shaving · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-28T20:02:31Z

*yak-tidy-2212*

Built: sightmap/sightkick#81 (branch signal-tools-schema, [e12f586](commit:e12f586)). `tools:` entries with `signal:` and `offers: [tools]` (a list, like causes/observes, rather than the scalar first sketched). Lint codes: tool.description, tool.name, tool.signal, tool.env-offers, tool.cannot-perform, tool.param-unknown, tool.param-kind, tool.param-optional, tool.read-required, tool.param-name, tool.offered-not-route (warning), tool.no-environment (warning). Retry-safety and other hints left to [sightkick-312b](/sightkick/yaks/31/sightkick-312b.md). Tack's webmcp env and first three tools: fullstorydev/potemkin draft PR (tack-signal-tools), lint clean with `--strict`, judge 560/560 + 219/219. Shear when #81 merges. Dok: §21 of signals-and-procedures.md.

#### 2026-12-29T23:37:42Z

*yak-tidy-2212 · kind: move · from: shaving · to: shorn · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
