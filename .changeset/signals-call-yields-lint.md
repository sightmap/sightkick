---
"@sightmap/sightkick": minor
---

Lint checks a call-site `yields:` the way it checks a `with:`: every key must be a yield of the callee (`yields.unknown`, with a did-you-mean from the callee's yields). `signal: ClickWithCount, yields: {nn: $n}` is an error naming the nearest yield; a key that is a parameter or a read the callee's own `yields:` leaves out says what it is instead. It covers a signal's calls and a check's `drive:` steps; `with:` is unchanged.

In a check's drive, a step's `yields:` is judged as the runner treats it: what the callee yields (a result, an explicit yield, a read nothing has bound) binds the capture, but a parameter the callee's `yields:` doesn't list (or a name it points at a different capture), or a read the capture already has a value for, is an input the call is pinned by, so the capture must be in scope (an unbound `$x` no longer slips into scope). A literal in a drive's `yields:` is held to the same rule as `with:`: a result can't be set to one (the expectation belongs in `expect:`).
