---
"@sightmap/sightkick": patch
---

A signal that causes nothing (a state, or a response it waits for) is an assertion when a procedure embeds it, not a reason the procedure can't run: after a click, `signal: ListShowsItems` needs nothing caused, so a check driving the procedure runs as a test instead of `check.cannot-run`. The signal on its own still reports "nothing to cause", and an embedded signal that does act and can't be performed is still named in the reasons. The planner reads the embedded signal as observations. What the embedded signal could not check in the environment is still reported as a note on the procedure, and a chain of such signals is inverted once per signal, not once per path.
