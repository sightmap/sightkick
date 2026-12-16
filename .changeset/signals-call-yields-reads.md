---
"@sightmap/sightkick": patch
---

A call's `with:`/`yields:` of a **read** the part takes off the page now brings the value back to the
caller. `signal: PickReminder, with: {label: Tomorrow}, yields: {until: $until}` names `until`,
which the part reads from a state; the driver counted any read as an input the caller supplies, so
nothing came back, `$until` stayed unbound, and the next step (`response: ...[remind_at=$until]`)
bound it from the response instead of comparing. The driver
now returns a read when the caller's capture has no value yet, and always when the signal's own `yields:`
names it; a capture the caller already had is still passed in and compared. Recognition already
compared (it binds the caller's capture from the part and compares a bound one), and is covered
by a test.
