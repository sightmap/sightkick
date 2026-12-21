---
"@sightmap/sightkick": minor
---

The CLI driver observes **history state**. `{history: replaced}` / `{history: pushed}` is checked while
driving: before a signal that reads one, the driver registers a script with the session
(`sightmap browser inject --persist`) that, from the start of every document, keeps the Navigation
API's account of the most recent navigation (`push`, `replace`, `reload`, `traverse`). A redirect
after a load is therefore the most recent navigation, and a signal can say that Back never returns to
the page that redirected. An environment that drives through `sightmap browser` lists `history` in
`observes:` and lint stops reporting the state as unobservable there.

The watcher is registered once per browser session, not once per run: the daemon keeps a persisted script, so every `signals check` against a long-lived session would otherwise add another copy that runs at every document. A run asks the page whether the watcher is already running (the variable it keeps the last navigation in) and registers it only when it isn't; the watcher is idempotent, so a probe that can't tell costs one more no-op run per document, never a missing observation.

A page the watcher never saw (loaded before the driver began watching) has no navigation to report, and a history check fails on it in either polarity: `negate: true` does not pass for want of an observation.
