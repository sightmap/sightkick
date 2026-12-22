---
id: sightkick-fab6
title: 'Lint: a yield alias that shadows another capture'
status: hairy
type: task
priority: 3
created: '2026-12-22T20:46:19Z'
parent: sightkick-ae5a
---

A signal can read both `$n` and `$m` and declare `yields: {n: $m}`. #64 made the driver and recognition resolve such aliases capture-first and consistently, but the declaration itself is confusing. Make a yield alias whose name shadows a different capture a lint error (or at least a warning).

From the Indent review of the sightkick PR stack (#51–#74, merged as d5c7308); moved from the potemkin farm's potemkin-821f.
