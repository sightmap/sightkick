---
id: sightkick-5b27
title: Harden Comp.prop resolution in the generator (test + cycle guard + multi-selector + prefix fallback)
status: shorn
type: task
priority: 3
created: '2026-09-02T01:05:38Z'
tags:
- generator
---

Follow-ups to [sightkick-b2a8](/sightkick/yaks/b2/sightkick-b2a8.md) (resolveExtractor). (a) GOLDEN/UNIT TEST: todo/search goldens only use raw-CSS extract, so the PATH.prop path is untested — add a fixture with Comp.prop (FlightCode.text style) asserting within='.child-sel'. (b) CYCLE GUARD: resolveExtractor recurses on leaf props with no visited/depth guard; a cyclic Comp.prop would loop (validate should prevent, but the generator shouldn't trust that). (c) MULTI-SELECTOR: relSelector uses Selectors[0] only; a component with N selectors should comma-join its relativized selectors (querySelector accepts a list) so any matches. (d) PREFIX-STRIP FALLBACK BUG: relSelector returns the child's ABSOLUTE selector when it doesn't start with owner+' ' — querySelector from the owner then mis-resolves (empty). Detect + warn, or handle non-prepend flattening.

#### 2026-09-02T01:18:11Z

DONE. compile.go: resolveExtractor now (1) cross-products multi-selector components into a comma-joined relative 'within' (relSelectors + crossJoin; querySelector accepts a selector list); (2) detects non-prepend flattening (stripOwnerPrefix ok=false) and warns compile.extract-relsel instead of emitting a silently-wrong absolute selector; (3) guards cyclic Comp.prop with maxExtractDepth=16 -> compile.extract-cycle error (terminates, no hang); (4) gates the Comp.prop path on the first segment naming a real child, so legacy raw-CSS extracts resolve verbatim + SILENTLY (no spurious warnings; goldens unchanged). New tests in comp_prop_test.go cover single/multi-segment/multi-selector/attr-leaf/raw-CSS resolution, predicate resolution, the cycle guard, and the prefix-fallback warning. All generator tests + todo/search goldens green; jetblue IR byte-identical.