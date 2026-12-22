---
"@sightmap/sightkick": minor
---

`sightkick signals check` can run part of an app's checks: `--file todo.yaml` (the checks declared in that `.sightkick/` file), `--match 'style/*on lists*'` (a name pattern; `*` matches any run of characters), both repeatable, and `--shard I/N` (every N-th of the selection, so N runs cover it once between them, for judging in parallel browser sessions). They narrow together with `--env` and the `[names...]`; a selection that the filters leave empty is an error rather than a pass (a valid shard of a small selection can be empty, and succeeds without starting a browser or device session). `--shard` takes exactly `I/N`; trailing text such as `1/2/3` is rejected.
