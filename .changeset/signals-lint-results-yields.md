---
"@sightmap/sightkick": minor
---

A signal's `results`, on the signature line of `signals lint` and in `--json`, is now built from its yields whose captures are observed (what a procedure returns, under the names a caller binds them), not from all of its captures. With an explicit `yields:` the old line named captures a caller can't use: `ToggleTodo` yields `{id: $id, completed: $now}`, and `results` said `now`; it now says `completed`. A list of observed values is `name[]`. `params` and `reads` are unchanged.
