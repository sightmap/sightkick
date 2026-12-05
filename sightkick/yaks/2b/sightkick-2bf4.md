---
id: sightkick-2bf4
title: 'runtime clickElement: dispatch at the hit-tested element (elementFromPoint + scrollIntoView), not the resolved node'
status: shorn
type: bug
priority: 1
created: '2026-09-04T04:06:19Z'
tags:
- runtime
---

Root cause of jb-select options not committing (and the general 'can't use the same affordance a user does' class): clickElement dispatches the pointer/mouse sequence on the RESOLVED corpus node, but a real click hit-tests to the topmost element at those coords, often an INNER child (e.g. jb-select-option > div.body) where the handler lives; an event dispatched on the ancestor never reaches it. Verified live: dispatching the same sequence on document.elementFromPoint(center) commits Gender/Month/Day/Year main-world (incl. long scrolled Year list after scrollIntoView). Fix: scrollIntoView({block:'center'}) if the center isn't in view, elementFromPoint at the node center, dispatch on that topmost element when it is the node or a descendant, else fall back to the node. General; also helps portal-rendered menus (coordinate-based). Supersedes the 'need a select_option op / keyboard / trusted round-trip' framing (see [sightkick-b5fd](/sightkick/yaks/b5/sightkick-b5fd.md)).

#### 2026-09-04T04:22:20Z

Done. clickElement now scrolls into view + dispatches at document.elementFromPoint(center) (topmost element, i.e. the inner child a real click hits), falling back to the resolved node when occluded/off-screen. dom.ts + click.test.ts (2 tests). Runtime bundle rebuilt + embedded copy synced.

#### 2026-09-05T01:16:25Z

Landed as PR #17 (fix/runtime-hit-tested-click), base main; async clickElement + hit-test. Changeset: patch. (Covers 6e12's follow-up too.)