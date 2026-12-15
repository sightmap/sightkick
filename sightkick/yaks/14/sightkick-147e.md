---
id: sightkick-147e
title: 'signals offered: which signals can start on the current page, with candidate parameter values'
status: hairy
type: feature
priority: 3
created: '2026-12-15T20:05:35Z'
parent: sightkick-ae5a
tags:
- doppelganger
---

**What.** A query that answers "which signals can start on this page right now, and with which values",
so a CUA harness (fs-simulacra), the tool export (sightkick-dec9) and a weighted sampler all get their
choice-point options from the corpus and the signals instead of hand-written rules.

**Why now.** Doppelganger (joel farm fullstory-b154, dok `/doks/topics/doppelganger-stack.md`). Clint's
fs-simulacra (cowpaths/mn `hackathon-fy27q4-doppelganger`, `users/jurassix/doppelganger/fs-simulacra/`)
decides what to offer the model with `requires`/`forbids` component queries per action in `actions.yaml`,
and lists each parameter's candidate values from a hand-picked page digest. Running a signal that can't
start costs `--wait-ms` (5 s) before failing. Clint asked whether this belongs in sightkick; Joel agreed
it does (2026-12-15).

**Shape (proposed).**

```
sightkick signals offered <app> [--on ENV] [--signal NAME...] [--json]
```

For each performable signal: `offered` true/false, and for each parameter either `candidates` (values
read off the page) or `free` (typed by the caller). With `--json`, a reason for each signal not offered
(the query that didn't match), so a binding can be debugged. A Go entry point beside `Invert` so the
export and harnesses call it without a subprocess.

**Plan.**

1. **Define "can start".** Invert the signal with the `first` policy and its parameters left open. It
   can start when the leading state steps (`Pre`, read before anything is caused) hold and the first
   act's target matches (`firstAct` in `plan.go`). A leading `one:`/`any:` can start if any arm can.
   Signals with no caused event are recognize-only and never offered (the same split `lint` reports).
2. **Open parameters.** Add a symbolic mode to the planner: a parameter used only in the first act's
   query (or a leading read) becomes a wildcard there, and the props it binds on the matching elements
   become its candidates (`ViewProduct` `$slug` from `ProductCard[product_slug=$slug]`). A parameter the
   page can't supply (`Search` `$term`) is `free`. Parameters bound later stay open and are not checked.
3. **Actionability.** "Matches" must mean visible and not covered. Clint's `forbids: [CartDrawer]` exists
   because the open drawer covers the page. Check what sightmap's probe already reports (visible, box,
   hit-test); if it can't say "covered", decide between a hit-test in sightmap and a corpus-level marker
   for modal components. Design fork: bring to Joel.
4. **One round trip.** Collect every leading query across the requested signals and read them with one
   `sightmap browser get --count` batch (as fs-simulacra does), so the answer costs well under a second.
5. **Intent labels.** Add an optional `intent:` to a signal, so the Doppelganger `intents.yaml` join
   becomes a field and the offered list carries it.
6. **Tests.** Planner-level tests (no browser) for the leading steps and symbolic parameters on todo and
   Meridian; a fake-backend test over captured page states; and a live comparison on Meridian
   (`fs-fieldlabs` `demoland/apps/meridian-outfitters/`, branch `joel/meridian-sightmap-sightkick`):
   on each of home, shop, search, product (drawer closed and open), checkout, the offered set must equal
   what Clint's `actions.yaml` offers, and every difference is explained.
7. **Adopt.** fs-simulacra's binding keeps only the digest and labels; offers and candidates come from
   `signals offered`. sightkick-dec9 exports the same set as tool schemas.

**Not in scope.** Whether a started signal will succeed (that's the run), weights (sightkick-58f1), or
WebMCP registration: stay at the high-level tool layer (Joel).
