---
id: sightkick-01d6
title: 'Follow sightmap''s narrowed browser surface: expect takes its predicates in the query, wait-for is gone'
status: shaving
type: task
priority: 2
created: '2027-01-01T20:51:08Z'
tags:
- webmcp
- cli
---

The sightkick side of `sightmap-afb5` (sightmap farm). sightmap's `browser expect` loses `--prop` (and `--text`, the list, request, console, storage and clipboard checks): a predicate is written in the query (`IssueRow[identifier=WEB-1][visible=true]`), and the page's own properties `visible`, `text`, `focused`, `value` and the box are query names. `browser wait-for` goes (`expect QUERY`, `expect --url`). Sightkick's CLI backend passes `--prop visible=true`, `--prop disabled!=true` and `--prop name=` (absent); `call --via cli` uses `wait-for --view/--component`. Both move to the new forms, and the skills stop naming the old ones. Needs the sightmap release that carries the change.

#### 2027-01-01T20:51:11Z

*poppy-design · kind: move · from: hairy · to: shaving*

moved: hairy -> shaving
