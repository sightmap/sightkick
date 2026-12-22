---
id: sightkick-5319
title: 'Lint: analyse a callee''s derived parameters in the caller''s cause state'
status: hairy
type: task
priority: 3
created: '2026-12-22T20:46:18Z'
parent: sightkick-ae5a
---

#67 made lint carry the cause state (none / load / act) through calls for `navigate:` classification, but the parameter kinds of a callee's derived parameters are still computed from the callee analysed standalone. A `navigate:` callee called after a click is observed there, so its captures should be results, not parameters.

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.
