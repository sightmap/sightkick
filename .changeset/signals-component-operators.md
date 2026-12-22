---
"@sightmap/sightkick": minor
---

Component predicates take `!=`, `>=`, `<=`, `>` and `<` as well as `=`, `^=` and `*=`, as response predicates already did (`TodoItem[state_type!=canceled]`, `ItemCount[count>=2]`), in states, list states, clicks and the other component queries a signal writes, and in recognition over a record. A missing property satisfies only `!=` (and not `!=""`: sightmap omits an empty property); `!=` is the negation of `=`, and the orderings compare as numbers when both sides are plain decimal numbers (integers exactly) and as strings otherwise, so ISO dates order. Recognition asks sightmap's own query, so a recorded run and the live page read a predicate the same way. A capture under one of them reads (including one bound by an earlier click) and can't bind. sightkick's own tool manifests refuse them (the in-page runtime knows only `=`, `^=`, `*=`). Needs a sightmap whose query grammar has them.
