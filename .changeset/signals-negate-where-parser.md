---
"@sightmap/sightkick": minor
---

A negated state (`negate: true`) can't carry a `where:` anywhere a state is written: the parser refuses it (`state.negate-where`) in a signal pattern, a drive and an `expect:` as it already did in a precondition's `holds:`. A negated state holds when nothing matches and binds nothing, so there is no capture for the `where:` to judge, and the driver, recognition and lint would each have read it their own way. A corpus with such a `where:` now fails to load; put the `where:` on a state that holds.
