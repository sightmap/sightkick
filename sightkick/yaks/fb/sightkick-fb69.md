---
id: sightkick-fb69
title: Manifest schema (live-flow-first; api optional; drop fetch)
status: shorn
type: decision
priority: 1
created: '2026-08-29T16:50:24Z'
parent: sightkick-9a2f
tags:
- generator
---

Define webmcp.tools.yaml (the skill layer). Live DOM flows are the spine; api is opt-in reads-only; drop mode:fetch entirely. Schema versioned as a CONSUMER format, NOT a sightmap SEP. Tools reference corpus entities by name; css: is the escape hatch. Carries ensure_view preconditions, fragments/composition, and journey/navigation/checkpoint declarations (see 1.4, 2.3).

#### 2026-08-29T17:22:55Z

Use Chip's webmcp.tools.yaml as starting-point/inspiration; extend with ensure_view, fragments, journeys. No code dependency on his impl.

#### 2026-08-29T17:41:07Z

Substantially implemented in the scaffold slice: manifest types + shallow validator (packages/generator/src/manifest). Vocabulary v1: modes live|api (no fetch); steps fill/click/wait_for/navigate/collect; ensure_view; where-by-declared-property; returns.extract; css escape hatch. Fragments/journeys NOT yet (deferred to spine work). Leave hairy until runtime validates the shape.

#### 2026-08-29T18:48:44Z

webmcp.tools.yaml format carries over; loader+validator reimplemented in Go.

#### 2026-08-30T18:48:58Z

New model: tools are ATOMIC + view-scoped (never cross a navigation); may bundle simultaneous sub-actions + optional same-page idempotency guard + rich returns (IDs+summary). journeys: become a TRANSITION GRAPH over tools compiled into guidance breadcrumbs (view-scoped + look-ahead), NOT an executor. Transition (navigation-causing) tools flagged same-doc vs cross-doc. No start_/continue_, no fetch, no executor.

#### 2026-08-31T21:51:22Z

RECONCILED to shipped state + closing. webmcp.tools.yaml is decided + implemented (Go loader+validator): atomic view-scoped tools; modes live|api (no fetch); actions fill/click/wait_for/navigate; component-only addressing via ONE compquery form (the css escape hatch mentioned in early notes was RETIRED — components-only); ensure_view; same-page idempotency guards; returns{value|list} (self-describing); journeys compiled to a guidance graph (breadcrumbs, not an executor). Only fragments/composition remains, tracked in 7dc9. Schema-decision done.