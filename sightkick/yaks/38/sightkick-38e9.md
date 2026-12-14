---
id: sightkick-38e9
title: 'Natural experiments: judge checks over captured sessions'
status: shorn
type: task
priority: 3
created: '2026-12-08T22:34:11Z'
parent: sightkick-ae5a
---

Run checks over captured live sessions rather than drives. The recognizer already reads only a Record. Gaps: (1) anchoring: find spans where the check's drive is recognized as a pattern, then judge expect relative to those spans, rather than assuming the record is the drive; (2) scenario as observed condition: an armed scenario (fail) must have a recognizable description (a 5xx on the path), so a natural failure counts; (3) fixture independence: classify checks whose expectations depend on fixture values (not judgeable on real data) vs relational ones; (4) a capture-to-Record adapter with state samples (component-watch style property changes, or replay-reconstructed DOM); (5) a report of instances found, pass/fail/can't-judge per check. Start with faked captures from sightmap browser recordings.

#### 2026-12-14T04:34:41Z

*signals-design · kind: move · from: hairy · to: shaving · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOALQ8XpIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-14T04:34:42Z

*signals-design*

Built and landed.

sightkick main (20c0a79, ab63cc0, a09f7f6; pushed to origin and local): (1) recognition over a change-driven state timeline: a capture may carry coverage; appear:/vanish: are transitions between consecutive samples; negated state, a state/edge inside without:, and hold: are judged over an interval; uncovered = unobserved, never a pass; no edge across a gap or replaced document. A check is found by its caused events and judged in a window ending at the person's next action (given at the start, condition in the window, drive as the app answered, then expect/without). (2) signals check --capture FILE [--capture ...] [--json] (chosen over recognize --checks: same verb, same verdicts). docs/capture-format.md is the contract for a recorder. dok section 20.

sightmap: browser watch (sightmap-a47b under sightmap-cd4b), branch browser-watch acdf0272 off origin/main, merged into local/integration (2531d6c1); ~/.local/bin/sightmap-int rebuilt. Not pushed to sightmap main.

potemkin main (5b68be59): village/todo/checks/captures/: record.mjs, planted.mjs, verify.mjs, four fixtures (normal, messy, fault, planted-toggle).

Numbers: old demo capture 3/15 checks counted. Persona sessions: normal+messy 9/15 with an instance, 9 pass, 0 fail; fault session: 6 checks with an instance, all pass, condition observed; planted bug (checkbox always completes): toggle-both-ways fails with evidence, nothing else fails; all four: 15/15 instances, 14 pass, 1 fail. Ablations: coverage removed -> judged on reads (6 instances, 6 can't judge, 0 fail); samples removed -> 0 pass 0 fail; no pass from an unobserved state.

Not done: demo runtime-log slides (potemkin-30c8, filed: the deck's live stages were already stale at HEAD).

#### 2026-12-14T04:34:42Z

*signals-design · kind: move · from: shaving · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOALQ8XpIBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
