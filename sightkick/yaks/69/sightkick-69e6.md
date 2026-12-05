---
id: sightkick-69e6
title: 'collect: query-based rows (rows: <compquery>)'
status: shorn
type: task
priority: 2
created: '2026-08-31T19:18:36Z'
parent: sightkick-205d
tags:
- generator
- runtime
---

First slice of 205d. collect: rows: <compquery> (target component = the row); fields stay declared properties of the target. Generator: compileQuery returns target props so fields resolve; collect branch on body.Rows. Runtime: collect uses resolvePath for rows. Convert burrito list_menu/view_cart.

#### 2026-08-31T19:26:05Z

DONE + live-verified. StepBody.rows (compquery); compileQuery returns target props; collect branch resolves fields against them and emits a Path (or flat locators for component form). Runtime collect uses resolvePath when step.path. burrito list_menu/view_cart -> rows:. runtime path.test covers collect-over-path; live list_menu returns all 5 items. False-alarm during test: burrito app briefly didn't mount on a fresh profile (transient SW race + degraded sightmap session), NOT the extension — remounted fine on retry with the extension.