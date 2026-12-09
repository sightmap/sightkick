---
"@sightmap/sightkick": patch
---

Pin how a signal says what an uncaught error is. The browser reports an uncaught exception or an
unhandled rejection at level `exception` and a `console.error` at level `error`, so a signal that
matched `level == error or level == exception` counted a failure the page had caught and logged as
a defect. The fix is in the corpus, not the generator: declare the defect once as a `messages:`
entry (`name: UncaughtException`, `level: EXCEPTION`) and let the signal say
`match: {message: UncaughtException}`. A test now checks that such a signal trips `without:` on an
exception and stays quiet over a handled `console.error`. No change to the generator's behaviour.
