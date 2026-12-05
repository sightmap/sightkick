---
id: sightkick-205d
title: Unify IR refs to compquery paths (collect/returns/guards + occurrence index; retire flat forms)
status: shorn
type: task
priority: 2
created: '2026-08-31T18:41:27Z'
parent: sightkick-9a2f
tags:
- generator
- runtime
---

The compquery-path spike landed query: for steps (fill/click/wait_for) + dropped css. Generalize: support query: for collect rows (target component's props for fields), returns.extract, and guards; carry compquery #N occurrence index into the IR + runtime (resolvePath currently ignores it, warns). Then decide whether to retire the flat component:+where: shorthand in favor of paths everywhere (a 1-part path), simplifying the IR (locators+where -> path) and the runtime (single resolver). Keep back-compat until the demos + burrito are migrated.

#### 2026-08-31T19:36:14Z

NON-ARRAY plan: (1) returns+guards query: manifest ExtractRef.Query + GuardRef.Query fields ALREADY exist (added when css dropped) but compileReturn/compileToolGuard don't use them yet -> wire them via compileQuery (returns target props to resolve returns.property). Add Path to IR Return+Guard (Go ir.go + ir.ts); runtime computeReturn uses resolvePath(path)[0], guardHolds uses resolvePath(path).length. (2) occurrence #N: compquery Query.Index is parsed but generator warns+ignores; carry it into IR (Path is a []PathPart alias -> promote to {parts,index} OR add index alongside path on step/return/guard) and runtime picks matched[index]. #N is single-element = non-array. (3) DECISION to raise: retire flat component:+where: (migrate search/todo/burrito manifests to query, regen goldens, drop resolveRef/compileWhere/firstMatch/filterWhere) vs keep both. Lean: unify to paths, but it's the bigger migration piece.

#### 2026-08-31T20:15:35Z

DONE (code+unit): retired flat component:/where: entirely (decision taken — matches the whole thread's 'subsume/simplify' direction). IR: dropped Where; promoted Path -> Query{parts,index?}; steps/returns/guards all carry one 'query'; returns.extract + guards wired via compileQuery; compquery #N occurrence index carried into IR + runtime (resolveQuery applies it) instead of warned. Runtime: single resolver resolveQuery; deleted firstMatch/filterWhere/queryLocators/interpWhere. Migrated search/todo/burrito manifests to query:/rows:. Goldens regenerated; go test + 30 runtime + 9 extension tests green; extension rebuilt. Deferred f3f8(a) returns-as-list (additive, easy follow-up). REMAINING GATE: shared live burrito re-verify with 88ba.

#### 2026-08-31T21:07:27Z

LIVE-VERIFIED end-to-end on burrito via the extension-injected WebMCP tools: list_menu (terse-fields collect) -> open_item (MenuCard[itemName] click+nav) -> choose_option (2-part scoped query) -> add_to_cart -> view_cart (collect) -> go_to_checkout -> set_field (TextField[label] FieldInput fill) -> place_order (returns the order id via OrderId). View-scoped registration re-registers per view; now/after_navigation guidance correct throughout. Committed: 87baf28 (unify) + 015469f (terse collect fields). f3f8(a) returns-as-list still deferred.