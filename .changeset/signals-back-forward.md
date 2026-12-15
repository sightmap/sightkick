---
"@sightmap/sightkick": patch
---

`back:` and `forward:` as caused events were parsed and performed but untested; they are now covered (driver, record and recognition, and lint: an environment must list them under `causes:`). The CLI driver goes through `sightmap browser back` / `forward`, which wait for the page and fail when the history has no entry that way, and falls back to `history.back()` over `eval` with a sightmap that lacks the verbs.
