---
id: sightkick-0f50
title: ensure_view-less tools fail component/query resolution (compiler scopes to globals-only when ensure_view omitted)
status: shorn
type: bug
priority: 2
created: '2026-09-05T03:11:01Z'
tags:
- generator
source: https://github.com/sightmap/sightkick/issues/9
---

From GitHub issue sightmap/sightkick#9 (Chip). Repros on @sightmap/sightkick@0.5.0 (also 0.3.0).

A tool that omits ensure_view fails compile.query-ref for any component it references, reporting 'Available: (none)', even though the component is validly declared on a view. Adding ensure_view: <View> -- naming the view the component already lives on, nothing else changed -- makes the identical query resolve. 'sightmap validate' passes both ways, so the corpus is fine; the strictness is the sightkick compiler. Contradicts the sightkick-authoring skill, which calls ensure_view 'optional but recommended'. Runtime side is already graceful (--via cli warns 'proceeding best-effort'), so this is compiler-only.

Root cause (generator/internal/gen/compile.go compileTool): when a tool has no ensure_view, view=nil, and effectiveComponents(nil)/allComponents(nil) return ONLY cc.c.GlobalComponents -- view-scoped components are dropped. So resolution runs against globals alone; with no global components the candidate set is empty -> 'Available: (none)'. ensure_view is de-facto REQUIRED for any tool referencing a view-scoped component.

Fix options:
1) Resolve ensure_view-less tools against the WHOLE corpus (union of every view's components + globals), matching the documented 'optional' contract and the runtime's best-effort behavior. Decide same-name-across-views handling (first-wins / error naming the views / require ensure_view only to disambiguate); allComponents (Comp.prop disambiguation) needs the same treatment.
2) If ensure_view is to stay required for resolution, emit a specific error ('references view-scoped component X but sets no ensure_view; add ensure_view: <View>') instead of 'Available: (none)', AND fix the sightkick-authoring skill to stop calling it optional.

Lean: (1) -- resolve against the whole corpus; keep ensure_view as the route/guard/disambiguation hint it's documented to be. Update the skill doc either way.

#### 2026-09-05T03:21:44Z

PR open: sightmap/sightkick#21 (fix/ensure-view-optional-resolution, base main, 'Fixes #9'). Compiler now resolves ensure_view-less tools against the whole corpus (union of all views' components + globals) in effectiveComponents/allComponents; view!=nil path unchanged. sightkick-authoring skill updated (+embedded regen). New compiler test incl. the issue repro. CI: generator+runtime green, MERGEABLE. -> shorn on merge.

#### 2026-09-06T23:01:37Z

Shorn: PR #21 merged to main (merge 92aa823) 2026-09-05. ensure_view now genuinely optional; compiler resolves corpus-wide when unset. CI was green.