---
"@sightmap/sightkick": minor
---

`sightkick signals run --human [--seed N]` acts like a person. It puts a short, varied pause (median 600 ms, 150 ms to 3 s) before every act after the first, and passes `--human --seed N` to each `sightmap browser` input command, so sightmap moves the pointer, scrolls and types like a person within each act. One seed drives both, so a run can be repeated. Web environments only. It needs a sightmap with `browser --human`.
