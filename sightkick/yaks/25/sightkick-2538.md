---
id: sightkick-2538
title: Signal parser and lint
status: shorn
type: task
priority: 3
created: '2026-12-07T19:14:22Z'
parent: sightkick-ae5a
depends_on:
- sightkick-7875
---

Parse signals, scenarios and environments (dok signals-and-procedures.md) against a sightmap corpus. Lint: every name resolves to a corpus entity; no selector outside the corpus; per signal and environment, recognizable / invertible / why not. Fixtures: todo's signals (potemkin todo yaks) and the larger app's paper cases, read locally from potemkin.

#### 2026-12-07T21:44:09Z

*signals-design*

Done and pushed (35ba0d5, 52782b2): generator/internal/signals parses, resolves and lints signals/scenarios/environments/checks against the corpus; 'sightkick signals lint <app> [--json]'; ~60 diagnostic codes, 14 negative fixtures, todo-next golden (lints clean). Decisions: negate:, scalar built-ins, set() vacuous on empty (dok); a drive may pin reads, not results (dok §6). Sightmap gaps worked around: compquery has no comparison operators or wildcard component; route params unexported; no reserved 'path' request field; no property index.

#### 2026-12-07T21:44:10Z

*signals-design · kind: move · from: hairy · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn
