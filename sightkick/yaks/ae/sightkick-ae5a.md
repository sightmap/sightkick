---
id: sightkick-ae5a
title: 'Signals and procedures: one notation to recognize, perform and judge behaviour'
status: shaving
type: feature
priority: 3
created: '2026-12-06T15:34:31Z'
---

Design: [[sightkick/doks/signals-and-procedures.md]]. A signal is a pattern over typed events and states over a sightmap corpus; read forwards it recognizes behaviour in a stream (analytics), read backwards in an environment that can cause its events it is a procedure (tools, test drivers), and drive+judge makes a check. Lives in sightkick, not the sightmap spec. Personas are out of scope for now (notes in the dok).

Working mode (Joel): iterate one careful step at a time, evaluating utility before the next. Bottom-up, driven by a small test app: potemkin's todo-next yaks (a copy of village/todo) exercise each sightkick step before the next starts. Order: paper exercise (b4c8) -> unpin sightmap -> parser and lint -> inverter and CLI driver -> checks with planted bugs -> recognizer (later, needs Fullstory captures). Each step updates the dok with what it learned.

Coupling rule: the corpus names structure; signals name behaviour using only corpus names; checks are derived from signals, never hand-written; prose holds only intent and feel.

#### 2026-12-07T01:20:33Z

*signals-design · kind: move · from: hairy · to: shaving · child: sightkick-b4c8 · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-22T21:53:29Z

*yak-tidy-2212*

Cleanup 2026-12-22: removed seven duplicate yaks (the move from potemkin-821f ran twice). The proposed line between sightmap browser primitives and sightkick behaviour is in [the boundary dok](/sightkick/doks/sightmap-boundary.md); its decisions are asked on [sightmap-afb5](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/af/sightmap-afb5.md) in the sightmap farm.
