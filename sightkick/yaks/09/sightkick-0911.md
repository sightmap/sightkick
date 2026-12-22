---
id: sightkick-0911
title: 'Preconditions: reject `extends: ""`'
status: hairy
type: task
priority: 3
created: '2026-12-22T20:46:19Z'
parent: sightkick-ae5a
---

Environments reject an empty parent with `env.extends-empty` (#68), but a precondition's `extends: ""` is still accepted and silently disables inheritance. Reject it the same way.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.
