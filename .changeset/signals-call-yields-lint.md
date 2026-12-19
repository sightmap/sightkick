---
"@sightmap/sightkick": minor
---

Lint checks a call-site `yields:` the way it checks a `with:`: every key must be a yield of the callee (`yields.unknown`, with a did-you-mean from the callee's yields). `signal: ClickWithCount, yields: {nn: $n}` is an error naming the nearest yield; a key that is a parameter or a read the callee's own `yields:` leaves out says what it is instead. It covers a signal's calls and a check's `drive:` steps; `with:` is unchanged.
