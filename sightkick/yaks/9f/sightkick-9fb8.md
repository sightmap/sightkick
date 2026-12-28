---
id: sightkick-9fb8
title: 'Spike: sightkick tools on a generated canvas (OpenUI or A2UI), where a screen is not a route'
status: hairy
type: spike
priority: 2
created: '2026-11-12T22:42:09Z'
tags:
- webmcp
- spike
---

sightkick registers tools per view, and a view is a route. In generated UI (a trip planner's `/plan/:tripId`, an OpenUI or A2UI surface) one route holds an unbounded, per-reply set of components, so route scoping says nothing about which tools make sense.

Try it on a generated-UI demo app (one that already has a sightmap corpus with a global "generated reply components" section and a trip store, and its design notes want an external agent to operate it): author tools for the fixed surfaces and for the generated cards (select flight, choose room), and see how view-scoped registration behaves as replies come and go.

Questions to answer:

- Can tools register when a component appears and unregister when it leaves (ui-sdk's registry approach), instead of per route?
- Is a generated card a sightmap component with a tool, or only a corpus entry?
- Does `ensure_view` need a notion of "reply topic"?

Compare with [sightkick-310b](/sightkick/yaks/31/sightkick-310b.md) (the burrito app).

#### 2026-12-28T18:23:43Z

*yak-tidy-2212*

Context 2026-12-24: tool gating defaults to route-anchored preconditions ([sightkick-dec9](/sightkick/yaks/de/sightkick-dec9.md), decision 4). A generated canvas is exactly the case where that says nothing, so a gate there would be tier 2: review the design with Joel before committing.
