---
id: sightkick-fc49
title: Keep the navigation log across a document replacement
status: hairy
type: task
priority: 3
created: '2026-12-22T20:45:48Z'
parent: sightkick-ae5a
---

The history watcher keeps its log in a document-local array. The driver now drains it before every action (#54), but whatever the replacing action itself logs (a router push just before a link click replaces the page) is lost with the old document. Keep the log outside the document (session storage, or a binding that streams entries to the driver) and drain it in order across replacements.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.
