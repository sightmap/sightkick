---
id: sightkick-2279
title: 'signals run --human: pace acts within a procedure and pass --human to sightmap'
status: shorn
type: feature
priority: 3
created: '2026-12-16T22:03:38Z'
tags:
- doppelganger
---

The sightkick half of sightmap-71d0 (human-like input in `sightmap browser`).

`signals run` (and `check`) can perform several acts in one procedure, and today they go back to back: `internal/signals/backend.go` starts one `sightmap browser click|hover|fill|keys` process per act, with no pause in between. A person pauses between acts, so sightkick owns the pacing *between* acts, and sightmap owns the motion *within* one.

- Add `--human` (and `--seed N`) to `signals run`/`check`. With it, sightkick puts a seeded, jittered pause between consecutive acts. A first cut could be a lognormal of a few hundred ms to a couple of seconds, longer after a navigation or a reveal, and nothing after a wait-only step.
- Pass `--human` plus a seed derived per act down to each `sightmap browser` call. That is the only way it is switched on, with no environment variable, so there is one way to do it (Joel, on sightmap-71d0).
- Callers that drive whole steps (fs-simulacra's executor) only add the flag. The harness's own think-time pause (the persona's dwell) stays between steps and is separate from this.
- Think about timeouts: a humanised act takes seconds, so `--wait-ms`-style budgets need to allow for it.

Depends on the `sightmap browser --human` flag (sightmap-71d0).

#### 2026-12-16T22:37:02Z

*Joel Webber · kind: move · from: hairy · to: shaving*

moved: hairy -> shaving

#### 2026-12-17T02:11:15Z

*delta:Doppelganger*

Built: `signals run --human --seed` on branch `joel/human-pace` (bc13bb0, local). Pauses between acts plus `--human --seed N` per sightmap call; `TestHumanPacePausesBetweenActs`. Used end to end by fs-simulacra run s4001-20261217T020008 (23 steps ok). `signals check` doesn't take --human yet. Details on sightmap-71d0.

#### 2026-12-17T02:27:49Z

*delta:Doppelganger*

PR: sightmap/sightkick#50 (branch joel/human-pace, changeset signals-run-human.md, minor). Depends on sightmap/sightmap#625.

#### 2026-12-17T16:43:14Z

*delta:Doppelganger*

Released in sightkick v0.10.0 (#50 signals run --human; Version Packages #48).

#### 2026-12-17T16:43:16Z

*delta:Doppelganger · kind: move · from: shaving · to: shorn · thread: ksQQioEFr9_SRoyNMgG0_HUW_pLOALXeCZIBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
