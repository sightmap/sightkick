---
"@sightmap/sightkick": minor
---

A precondition's `holds:` items take a `where:`, like any state: `- state: 'Team[id=$team]'` with `where: $team != $primary`, or `- {list: Project, field: team, as: $teams}` with `where: count($teams) > 1`. The state holds when some match satisfies its captures and the `where:` together (the first such match binds, as for a capture without one); a precondition whose `where:` nothing satisfies is "precondition not met", and `given:` is recognized the same way at the start of a span. Lint checks the `where:` against what the states before it bind.

A negated state (`negate: true`) holds when nothing matches, so it can't carry a `where:`: lint refuses the combination (`state.negate-where`) instead of the live check and the recorded check each reading it their own way.

A `where:` on an `at:` item is judged too, in a precondition, a drive or an `expect:`: the live check used to skip it, so it passed where a recorded session would be rejected.
