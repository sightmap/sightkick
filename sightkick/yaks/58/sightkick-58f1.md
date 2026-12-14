---
id: sightkick-58f1
title: Weighted choice points and a sampler policy (personas)
status: hairy
type: feature
priority: 3
created: '2026-12-14T20:42:30Z'
parent: sightkick-ae5a
depends_on:
- sightkick-703a
- sightkick-ffa4
---

Dok §10 says a persona is a distribution over a signal's inversion class. The hackathon discussion (joel farm /doks/topics/doppelganger.md) refines it: weights for one:/any: branches and each: orders, estimated by counting which branch matched in recognized sessions; counts (rep:) and session length drawn jointly from a real session's profile row, not from independent per-loop weights; pacing (dwell) from a measured fit, respecting within: deadlines. Every sample stays a trace the signal accepts. Needs: notation for weights (or a separate policy file keyed by choice-point labels), a sampler that emits a concrete procedure for signals run, seeded. Depends on rep: in recognition for estimation.
