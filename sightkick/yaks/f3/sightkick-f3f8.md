---
id: sightkick-f3f8
title: 'Design: multiple-matches + array-shaped tool results'
status: shorn
type: decision
priority: 2
created: '2026-08-31T19:18:29Z'
parent: sightkick-9a2f
tags:
- generator
- runtime
- webmcp
---

Today a compquery path resolves to a set but click/fill/wait_for/return take the FIRST match; collect is the only many-shaped op. As query paths generalize, work out the design for: (a) ops that legitimately act on N elements (e.g. select all, clear all); (b) tool RESULTS that are arrays/nested (collect already returns items[]; returns.extract is single-value only). Questions: how does a tool signal 'expects exactly one' vs 'many' (occurrence #N, a first|all|one modifier, or op semantics)? Should returns support list/array extraction (map a compquery over matches -> [{...}]) like collect does, unifying collect and returns? How do rich array results serialize in the WebMCP envelope for agents? Decide before we retire the flat forms (205d).

#### 2026-08-31T19:36:14Z

COMPLEXITY SPLIT (for 'is array too complex'): (a) ARRAY RESULTS = returns-as-list: returns gains a list kind mapping a compquery over matches -> [{...}] with fields, mirroring collect's compile+runtime. UNIFIES collect+returns. NOT too complex -> can ride with 205d. (b) MULTI-ELEMENT ACTIONS = click/fill on N (click-all/fill-all): bigger semantic design, unclear use cases -> DEFER. So do (a) opportunistically, defer (b).

#### 2026-08-31T21:43:42Z

DONE (a) array results: unified on returns{value|list}, retired the collect step. list return maps a compquery over every match -> [{fields}]; read-only tools drop steps; set_sort folds read into returns.list. Committed. Live-verified read-only list_menu. (b) multi-element ACTIONS (click-all/fill-all) still deferred -> split into its own yak.