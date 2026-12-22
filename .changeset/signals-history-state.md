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

The watcher is registered once per browser session, not once per run: the daemon keeps a persisted script, so every `signals check` against a long-lived session would otherwise add another copy that runs at every document. A run registers the watcher unless the session lists a persisted script and the page shows the watcher's marker (the variable it keeps the last navigation in); a page that kept the marker after `sightkick browser` cleared the session's scripts is not taken for a registration. The watcher is idempotent, so a probe that can't tell costs one more no-op run per document, never a missing observation.

A page the watcher never saw has no navigation to report, and a history check fails on it in either polarity: `negate: true` does not pass for want of an observation. That includes a page the watcher joined late (loaded before the driver began watching, without a `navigate:` first): only a document the watcher runs in from its start is read as a push, however it was loaded.

`hold:` and `after:` work on a history state: `{history: replaced, negate: true}` with `hold: 1s` says the entry stays unreplaced for a second. Without `hold:`, a negated history check asserts the state at the first read, which is the page as loaded, so a redirect that comes later does not fail it. A read that fails while a redirect replaces the document is tried again, and its error is reported only if the wait ends on it.
