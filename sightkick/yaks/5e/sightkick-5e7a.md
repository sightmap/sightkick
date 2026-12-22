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
