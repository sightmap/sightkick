---
id: sightkick-b2a8
title: Generator resolves sightmap Comp.prop cross-refs (was treating them as raw CSS)
status: shorn
type: task
priority: 3
created: '2026-09-01T23:47:53Z'
tags:
- generator
---

BUG (found by running injected tools live on jetblue.com): parseExtractor treated any non-keyword extract: string as a raw CSS 'within' selector. But sightmap SEP-0010 uses PATH.prop component cross-references (FlightCode.text). So Comp.prop compiled to within='FlightCode.text' -> runtime querySelector('FlightCode.text') -> null -> ''. list_flights/list_fares returned all-empty fields; FlightCard[flight_no] predicates never matched. FIX (compile.go): resolveExtractor now walks the PATH against the flattened child set (childOf by ParentChain), expresses each child's selector RELATIVE to its owner (strip owner prefix), and carries the leaf kind -> e.g. FlightCode.text => {kind:text, within:'.flight-codes'}. exists:PATH resolved the same way. Legacy raw-CSS fallback kept (goldens unchanged). Verified live: list_flights now returns {flight_no:'B6 123',stops:'Nonstop',duration:'5h 59m'}; select_fare({flight:'B6 523',cabin:'Mint'}) clicks the right flight's Mint fare. FOLLOW-UP: add a golden/unit test exercising Comp.prop resolution (todo/search goldens only use raw CSS, so this path is currently untested).
