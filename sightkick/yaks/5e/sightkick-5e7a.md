---
id: sightkick-5e7a
title: Focus and blur actions drain the navigation log first
status: hairy
type: task
priority: 3
created: '2026-12-22T20:45:50Z'
parent: sightkick-ae5a
---

The focus:/blur: action (#74, later aligned with r.beforeAct() in review) — check that every caused action, including focus and blur, drains the page's navigation log before acting, so no in-document navigation is misordered. Low priority while focus never replaces the document.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.

#### 2026-12-22T21:53:30Z

*yak-tidy-2212*

Would be obviated if sightmap records navigations in its daemon (asked on [sightmap-afb5](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/af/sightmap-afb5.md) in the sightmap farm; see [the boundary dok](/sightkick/doks/sightmap-boundary.md) section 3): sightkick would read that log and drop its injected watcher.
