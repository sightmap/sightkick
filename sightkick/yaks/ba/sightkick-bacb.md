---
id: sightkick-bacb
title: 'Runtime: keep unchanged tools registered across SPA navigation'
status: shorn
type: bug
priority: 2
created: '2026-12-24T14:47:46Z'
parent: sightkick-3abf
---

boot.ts refresh() unregisters every view-scoped tool and registers them again on each path change ([boot.ts](code:packages/runtime/src/boot.ts#L189-L225), called from onNav at #L385-L390), even when the new path offers the same tools (e.g. /team/WEB/active to /team/WEB/all). Native WebMCP gives each registration a new identity, so an agent holding the old list gets "WebMCP tool registration is stale" (seen in ChatGPT desktop on the probe, 2026-12-24) for tools that never changed.

Fix: diff the wanted set against the registered one; abort only tools leaving, register only tools arriving, and fire one toolchange per real change. Also evaluate after the page settles, so a route render does not drop and re-add a tool.

#### 2026-12-28T18:23:44Z

*yak-tidy-2212*

Part of [sightkick-de22](/sightkick/yaks/de/sightkick-de22.md) (where each tool is offered).

#### 2026-12-28T21:39:36Z

*yak-tidy-2212*

Fixed on #82: boot.ts diffs registrations; unchanged tools keep their registration across path changes.

#### 2026-12-29T23:37:43Z

*yak-tidy-2212 · kind: move · from: hairy · to: shorn · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn
