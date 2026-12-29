---
id: sightkick-de22
title: 'Offer each tool where it can start: offered: preconditions, settle, diff'
status: shorn
type: task
priority: 2
created: '2026-12-28T18:23:21Z'
parent: sightkick-dec9
depends_on:
- sightkick-2473
- sightkick-bacb
tags:
- webmcp
---

Register a tool while its `offered:` precondition holds (default: the route-anchored one from the signal's leading `{at:}`), evaluated after the page settles, changing only the tools that come or go ([sightkick-bacb](/sightkick/yaks/ba/sightkick-bacb.md)). Other leading states are call-time requirements. Pause for a design review with Joel the first time a tier-2 gate is wanted.

#### 2026-12-28T21:39:36Z

*yak-tidy-2212*

Built on #82: offered gate = the route of the offered: precondition's at: view (else the signal's leading at:); registration diffed ([sightkick-bacb](/sightkick/yaks/ba/sightkick-bacb.md)). **Tier-2 case found, paused for review with Joel:** Tack's archive_issue only works on a completed issue (palette has no archive otherwise). Kept route-gated (OnIssuePage) with the requirement in its description; the call fails not_done listing the palette's actions. Candidates: a call-time `requires:` precondition with its own message, or an opt-in gate on OnCompletedIssuePage.

#### 2026-12-29T23:37:41Z

*yak-tidy-2212*

Tier-2 case settled with Joel's go-ahead: keep the route gate and add a call-time `requires:` (merged in #84). Tack's archive_issue requires OnCompletedIssuePage; ChatGPT also inferred the need from the description alone and set the issue Done first.

#### 2026-12-29T23:37:43Z

*yak-tidy-2212 · kind: move · from: hairy · to: shorn · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn
