---
"@sightmap/sightkick": minor
---

An `establish:` binding may carry `yields:`, values the app knows and no page state shows: `HasItem: {url: '/items/ITEM-77?fixture=seed', yields: {id: ITEM-77}}`. A precondition yields it like any capture (`yields: {id: $id}`) when no state binds `$former`; every environment that establishes the precondition must then say it, and a check given the precondition reads `$id` as usual. A yield a state shows can't also be supplied. A check that reads a supplied value can't be recognized in a captured session (lint says so under the table, and `signals recognize` refuses it).
