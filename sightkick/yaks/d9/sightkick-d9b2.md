---
id: sightkick-d9b2
title: 'Tool-authoring guidance: address controls by STABLE component identity, not brittle query-time re-derivation ([label*=..])'
status: dead
type: task
priority: 2
created: '2026-09-07T01:53:43Z'
tags:
- authoring
- skills
- generator
---

Part of tool-first authoring, on identity + selector resilience. Concrete sightkick-authoring skill change.

Problem (from a jetblue.com .sightkick/checkout.yaml): tool steps address form fields by re-deriving a brittle discriminator at QUERY time -- FormField[label*='Title' i] SelectTrigger, FormField[label*='First' i] FieldInput, etc. The label text is the least stable handle on the page: it churns across floating-label/i18n/renamed variants (a live failure on jetblue.com checkout). The DOM offers stable hooks the tool ignores: .title-field/.first-name wrapper classes, aria-haspopup=listbox, aria-labelledby, and the input's autocomplete/name.

Guidance to add:
- Prefer addressing a control by a STABLE component identity (a component whose selector/discriminator is a stable class/aria/autocomplete/data hook) over re-deriving a brittle discriminator (label substring) in the tool query.
- When to define a SPECIFIC component (TitleField -> .title-field) vs query a GENERIC one (FormField[disc=..]): weigh brittleness heavily; a generic FormField keyed on label text is often a fool's errand when per-field stable hooks exist. A generic component is fine ONLY when it carries a STABLE discriminator (see the sightmap structural-discriminator work).
- Keep label text for human legibility / tool descriptions, not as the addressing key.

Cross-repo (prose link; no formal facility): pairs with [sightmap-720d](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/72/sightmap-720d.md) (property purpose), [sightmap-a9e0](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/a9/sightmap-a9e0.md) (structural/child-attr discriminator), [sightmap-6321](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/63/sightmap-6321.md) (extraction). This is the tool-side of making jetblue checkout resilient.

#### 2026-09-07T01:54:39Z

Pairs with [sightmap-a9e0](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/a9/sightmap-a9e0.md) (structural discriminator) / [sightmap-720d](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/72/sightmap-720d.md) (property purpose).

#### 2026-12-28T18:23:41Z

*yak-tidy-2212*

Obviated 2026-12-24: the hand-written tool layer is being removed (sightkick-79f1, decision 5 on sightkick-dec9); tools now come from signals. Anything still worth keeping is carried by sightkick-79f1 or the signal-tool slices under sightkick-dec9.

#### 2026-12-28T18:23:41Z

*yak-tidy-2212 · kind: move · from: hairy · to: dead · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> dead