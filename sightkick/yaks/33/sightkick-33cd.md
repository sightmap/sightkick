---
id: sightkick-33cd
title: Preconditions and bindings in place of fixtures (design sketch)
status: shorn
type: feature
priority: 3
created: '2026-12-12T23:43:43Z'
parent: sightkick-ae5a
---

Design discussion with Joel: sightkick owns what must hold before a check drives (a precondition: a state that may capture), and what the app does; the app owns how to reach that state (a per-environment binding: an opaque hook). sightkick runs the binding, then verifies the precondition. Seed data leaves sightkick. One check runs as a test (given established) or as a natural experiment over captures (given recognized). Faults become declared conditions with an observable description, bound per environment (an app hook, or generic driver interception). The attached sketch rewrites village/todo/.sightkick in this structure. Not built; for review.

[preconditions-sketch/](sightkick-33cd/preconditions-sketch/)

#### 2026-12-13T16:34:28Z

*signals-design*

Sketch updated after discussion: conditions are named signals over uncontrollable events, verified during the drive (condition not met = error); given: verified after setup (precondition not met = error); expect: takes inline patterns, so the predicate signals OldestFirst and EmptyFilter moved into checks. Invariants deferred to sightkick-985d.

#### 2026-12-13T17:06:35Z

*signals-design · kind: move · from: hairy · to: shaving · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOALFeC5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-13T21:10:04Z

*signals-design*

Built and landed.

sightkick (main, 5b1d25f, 5f48a0d): preconditions (holds/at/negate/extends/yields), conditions (params/observed with {{param}} substitution keeping ranges), check given:/condition:, environment establish:/condition: bindings (url, http, launch, procedure, driver), inline expect:/without:, per-check per-environment runnability table in lint, coverage for unused preconditions/conditions and unknown binding names. Fixtures and scenarios are removed (using one is an error naming its replacement). Recognition: given: is recognized at the start of the drive's span; a span counts only if the condition's observed: occurs; signals recognize reports checks as natural experiments. dok §19 added, §5.7 and §15 marked superseded (farm).

potemkin (main, 24f5f1fa): village/todo migrated. .sightkick/ split into signals.yaml / checks.yaml / environments.yaml; seeds moved to server/seeds.yaml (?fixture= hooks kept); BUILD.md, READMEs, rebuild kit updated; test-web-generic added (procedures + driver).

Differences from the sketch: latency takes a min parameter beside ms (a 2000 ms delay is logged as 1999); a procedure binding needs its own with: per step for MixedList; sightkick lists 15 behaviour checks (the sketch said 16; unknown-fixture-falls-back-to-seed moved to server/serve.test.ts). A check with no env: defaults to test-cli when that environment exists.

Proof: sightkick gate green; lint --strict --coverage clean on todo; judge.sh passed 4 times (15/15, 31/31 style, gallery, typecheck); --on test-ios 15/15 on iOS 26.2; planted bugs: web 14/14, gallery 3/3, server 3/3 on web and on iOS, iOS-only 5/5, no false blame; test-web-generic 14 pass + 1 skip (EmptyList unbound by design) on a sightmap with browser intercept; error paths shown (precondition not met: EmptyList with a bad seed name; condition not met: fail(AddTodo) with a wrong path); npm test 445/445, typecheck clean.

#### 2026-12-13T21:10:24Z

*signals-design · kind: move · from: shaving · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOALFeC5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn

#### 2026-12-13T21:10:24Z

*signals-design · kind: change*

Preconditions, conditions and per-environment bindings replace fixtures and scenarios in signals checks; village/todo is the exemplar.
