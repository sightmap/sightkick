---
id: sightkick-ae5a
title: 'Signals and procedures: one notation to recognize, perform and judge behaviour'
status: shaving
type: feature
priority: 3
created: '2026-12-06T15:34:31Z'
---

Design: [[sightkick/doks/signals-and-procedures.md]]. A signal is a pattern over typed events and states over a sightmap corpus; read forwards it recognizes behaviour in a stream (analytics), read backwards in an environment that can cause its events it is a procedure (tools, test drivers), and drive+judge makes a check. Lives in sightkick, not the sightmap spec. Personas are out of scope for now (notes in the dok).

Working mode (Joel): iterate one careful step at a time, evaluating utility before the next. Planned order, each filed when the previous lands: (1) paper exercise on real cases; (2) a recognizer prototype over a recorded trace; (3) an inverter that derives a procedure and runs it through sightmap browser; (4) checks as drive+judge, compared against existing hand-written checks; (5) continuations for nested procedures. Each step updates the dok with what it learned.

#### 2026-12-07T01:20:33Z

*signals-design · kind: move · from: hairy · to: shaving · child: sightkick-b4c8 · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving
