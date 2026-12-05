---
id: sightkick-c7ed
title: Parent-scoped component selection (where on an ancestor / descendant targeting)
status: shorn
type: task
priority: 2
created: '2026-08-31T14:49:52Z'
parent: sightkick-7dc9
tags:
- generator
---

Surfaced authoring the burrito example: a step/return where-clause filters the TARGET component by its OWN declared property, so you can't express 'the OptionButton labelled X WITHIN the OptionGroup named Y' or 'the FieldInput inside the TextField labelled Street'. Repeated child labels (option 'none' across Rice/Beans/Salsa/Extras) become ambiguous, and children with no distinctive own-property (delivery FieldInputs, no placeholder) are untargetable. sightmap's own query language HAS descendant scoping (A B, and predicates on ancestors); the sightkick manifest should borrow it: allow a scoped ref like {component: OptionButton, within: {component: OptionGroup, where: {name: X}}, where: {label: Y}}, compiled to a scoped locator/filter in the IR + runtime. Until then, css escape hatch or unique labels only.

#### 2026-08-31T18:27:21Z

REFRAMED (agreed): adopt the sightmap compquery grammar as the manifest's element-addressing syntax instead of a bespoke within: clause. compquery IS at pinned v0.28.0 (pure parser, no browser deps) and its parser passes {{param}} through (quoted + bareword). Split: reuse compquery.ParseQuery in the GENERATOR; do NOT use Resolve/FindCandidates (they need the live component tree + matcher = firewall). Generator compiles the parsed Query into a sightmap-free IR PATH (descendant chain of {selectors, predicates{extractor,op,value,ci}}); runtime resolves it via DOM-containment scoping (target=last part; first match for click/fill/wait_for/return, all for collect). Subsumes the parent-scoping need (OptionGroup[name=Rice] OptionButton[label={{option}}]; TextField[label=Street] FieldInput). Also: DROP the css: escape hatch entirely (manifest = 100% component-space; grow the corpus when something's unaddressable, e.g. add OrderId to burrito for place_order). collect: rows=query + fields=declared row-component properties (no per-field CSS/queries; corpus models extraction). Retitle-in-spirit: 'compquery paths in the manifest'.

#### 2026-08-31T18:41:27Z

DONE (core) + live-verified. compquery paths landed: generator reuses compquery.ParseQuery, compiles Query -> sightmap-free IR Path (PathPart{locators,preds{extractor,op,value,ci}}); runtime resolvePath does DOM-containment scoping. css escape hatch REMOVED from manifest (component-only). burrito converted: choose_option group-scoped {group,option} (CI labels), set_field fills TextField[label] FieldInput, place_order reads OrderId component (added to burrito corpus) instead of css. Live: group-scoped 'none' disambiguation works (Rice/none selected, Beans untouched); CI matched capitalized 'Protein'; set_field filled Street; place_order=Order BC-VG7V20. Parent-scoping (c7ed's original intent) fully subsumed. Follow-ons filed: runtime-vs-lib text extraction discrepancy; full IR unification (collect/returns/guards query, occurrence index, retire flat forms).