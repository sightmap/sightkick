---
"@sightmap/sightkick": patch
---

The CLI driver performs `back:` and `forward:` through `sightmap browser back` and `forward` (sightmap v0.42.0), which wait for the page to settle and fail when the history has no entry to go to. A check that does `back:` on an empty history used to pass silently and now fails. With a sightmap that lacks the verbs, the driver falls back to `history.back()` and `history.forward()` over `eval`, as before. An environment must list `back` and `forward` under `causes:` to run a check that uses them.
