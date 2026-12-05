---
id: sightkick-22ed
title: 'returns as recursive projection: value|object|list, mutually nestable'
status: hairy
type: task
priority: 2
created: '2026-09-01T16:26:51Z'
tags:
- generator
- runtime
---

Unify the returns surface into one recursive shape rooted at a DOM scope: value (scalar property), object (fields projected from one element found by a query within scope), list (fields projected from each match). Any field may itself be a shape -> nesting falls out (e.g. a cart object with a nested lines list). DOM mapping is recursion over existing primitives (resolveQuery + extract); only new primitive is scoping resolveQuery within a parent element (today it starts at document). IR Field becomes recursive; runtime gets a recursive projector; compiler recurses resolving each nested query's target props. Subsumes value+list as degenerate cases; enables rich single-call returns (fewer agent turns). NOT blocking first-light; build after the extract->value rename.
