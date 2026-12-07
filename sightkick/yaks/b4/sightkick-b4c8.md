---
id: sightkick-b4c8
title: 'Paper exercise: express real Burrito cases and a set of existing end-to-end checks in the signal notation, derive procedures by hand'
status: shorn
type: task
priority: 3
created: '2026-12-06T15:34:32Z'
parent: sightkick-ae5a
---

Test the notation in the dok before any code. Express, in the dok's notation: (a) the Burrito cases in the dok, checked against the real corpus (persona demo's burrito/.sightmap, potemkin village/burrito) and filling in the names it assumes; (b) about ten existing end-to-end checks from another app, chosen to cover timing (read after 1 s, not before), fault injection, capture comparison (a created id appears), lists (sequence and order), absence, and a multi-page flow (that app's specifics stay in its own repo; only the generic findings come back here); (c) one analytics signal over a recorded session. For each, derive the procedure by hand with the inversion table and compare it with the existing check or tool. Record every place the notation can't say something, says it awkwardly, or where inversion gives the wrong procedure. Output: a findings section in the dok and a short list of notation changes. Done when Joel has reviewed the findings and decided whether step 2 (a recognizer prototype) is worth doing.

#### 2026-12-07T01:20:33Z

*signals-design · kind: move · from: hairy · to: shaving · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-07T01:27:55Z

*signals-design*

Paper exercise written up: dok §12 (generic findings, 8 notation changes, recommendation to build the inverter before the recognizer). The larger app's cases are kept in that app's own repo. Waiting on Joel's review before shearing.

#### 2026-12-07T19:15:34Z

*signals-design*

Notation changes 1-6 folded into the dok (§2 states, events, captures; §3; §5.7; §7); 7 and 8 kept as open questions §11.6-7. Recommendation (inverter before recognizer) adopted by Joel. Shorn.

#### 2026-12-07T19:15:36Z

*signals-design · kind: move · from: shaving · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
