---
"@sightmap/sightkick": patch
---

A call's `with:`/`yields:` of a **read** the part takes off the page now brings the value back to the caller. `signal: PickReminder, with: {label: Tomorrow}, yields: {until: $until}` names `until`, which the part reads from a state; the driver counted any read as an input the caller supplies, so nothing came back, `$until` stayed unbound, and the next step (`response: ...[remind_at=$until]`) bound it from the response instead of comparing. The driver now returns a read when the caller's capture has no value yet, and always when the signal's own `yields:` names it; a capture the caller already had is still passed in and compared. Recognition already compared (it binds the caller's capture from the part and compares a bound one). When the path the driver took never read the value the caller asked for (a read inside an `any:` arm it didn't take), the call now fails with `yielded no "n" to bind` instead of leaving the capture unbound.

A part whose `yields:` gives a name to a different capture than the one it reads under that name (`yields: {n: $m}` beside a read of `$n`) keeps a caller's `with: {n: 3}` a pin of `$n`: the driver no longer compares `$m` with 3 when the call ends, and recognition binds the same capture, both resolving the name capture-first as the part's other lookups do.
