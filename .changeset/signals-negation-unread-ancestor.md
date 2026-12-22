---
"@sightmap/sightkick": minor
---

Recognition refuses a negated state it judged over a sample that never read the bound ancestor's properties, as unobserved (the signal is unjudged), where it used to hold. For `state: 'TodoItem[id=$id] TodoDeleteButton'` with `negate: true`, rows that carry no `TodoItem.id` (a recording from a sightmap that can't read an ancestor's properties) select nothing, which a plain state treats as no match and a negation read as a pass. "Nothing matches" can't be shown by a sample that never read what it would match on, as for any other part of a record the capture doesn't cover. A sample with no rows at all still shows the negation holding.
