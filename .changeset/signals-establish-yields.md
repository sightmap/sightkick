---
"@sightmap/sightkick": minor
---

An `establish:` binding may carry `yields:`, values the app knows and no page state shows: `HasItem: {url: '/items/ITEM-77?fixture=seed', yields: {id: ITEM-77}}`. A precondition yields it like any capture (`yields: {id: $id}`) when no state binds `$former`; every environment that establishes the precondition must then say it, and a check given the precondition reads `$id` as usual. A yield a state shows can't also be supplied. A check that reads a supplied value can't be recognized in a captured session (lint says so under the table, and `signals recognize` refuses it).

Only the given precondition's own binding-supplied yields reach the check: a procedure's source binding can carry yields of its own, and those neither replace a value the target's states read off the page nor hand the check a name the target never declared. Lint counts the chain's yields by the same rule.
