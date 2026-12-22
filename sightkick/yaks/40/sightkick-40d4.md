---
id: sightkick-40d4
title: Check that every caused action drains the navigation log first
status: dead
type: task
priority: 3
created: '2026-12-22T20:46:20Z'
parent: sightkick-ae5a
---

Confirm every caused action, including `focus:` and `blur:` (#74, aligned with `r.beforeAct()` in review), drains the page's navigation log before acting, so no in-document navigation is misordered. Low priority while focus never replaces the document.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.

#### 2026-12-22T21:44:49Z

*yak-tidy-2212*

Duplicate of [sightkick-5e7a](/sightkick/yaks/5e/sightkick-5e7a.md): the move from the potemkin farm (potemkin-821f) ran twice. Keeping the earlier copy.

#### 2026-12-22T21:44:49Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead
