---
id: sightkick-38e9
title: 'Natural experiments: judge checks over captured sessions'
status: shaving
type: task
priority: 3
created: '2026-12-08T22:34:11Z'
parent: sightkick-ae5a
---

Run checks over captured live sessions rather than drives. The recognizer already reads only a Record. Gaps: (1) anchoring: find spans where the check's drive is recognized as a pattern, then judge expect relative to those spans, rather than assuming the record is the drive; (2) scenario as observed condition: an armed scenario (fail) must have a recognizable description (a 5xx on the path), so a natural failure counts; (3) fixture independence: classify checks whose expectations depend on fixture values (not judgeable on real data) vs relational ones; (4) a capture-to-Record adapter with state samples (component-watch style property changes, or replay-reconstructed DOM); (5) a report of instances found, pass/fail/can't-judge per check. Start with faked captures from sightmap browser recordings.

#### 2026-12-14T04:34:41Z

*signals-design · kind: move · from: hairy · to: shaving · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOALQ8XpIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving
