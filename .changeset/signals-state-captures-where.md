---
"@sightmap/sightkick": patch
---

A state holds when some match satisfies its captures and its `where:` together. The CLI driver read only the first row of a state's last component, so a `where:` that rejected it failed the step though a later row satisfied it, and a capture on an ancestor compound never bound. A state now searches the rows (and, outside in, the ancestors) for the first match, in document order, whose captures and `where:` hold together, polling until the state's wait runs out; a row lacking a captured property is no candidate.
