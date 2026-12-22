---
"@sightmap/sightkick": minor
---

A `driver:` condition binding takes `nth: N` (from 1): only the Nth matching request is intercepted, the earlier ones go through untouched. `driver: {intercept: '{{request}}', status: 500, nth: 2}` refuses the second call, so a check can let a save through and refuse its retry, which is the same request. It runs as `sightmap browser intercept add REQUEST --skip N-1 --times 1` (needs a sightmap with `--skip`); lint checks `nth` is a whole number from 1, and a templated `nth` is checked when the check is set up.
