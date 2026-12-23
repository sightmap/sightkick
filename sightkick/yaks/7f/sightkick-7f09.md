---
id: sightkick-7f09
title: 'Generator: accept a global component nested in a container by the DOM, as signals do'
status: hairy
type: task
priority: 3
created: '2026-12-23T15:19:38Z'
parent: sightkick-3abf
tags:
- webmcp
---

A tool query like `IssueDetail IssueProperties PropertyChip[property=...]` warns `compile.query-descendant` ("PropertyChip is not a descendant of IssueProperties in the corpus; using a corpus-wide match") although the corpus means exactly that: PropertyChip is a global component that the description says sits in each PropertyRow. Signals accept the same query silently. The generator and the signals resolver should read descendant queries one way.
