---
"@sightmap/sightkick": minor
---

Component predicates take `!=`, `>=`, `<=`, `>` and `<` as well as `=`, `^=` and `*=`, as response predicates already did (`TodoItem[state_type!=canceled]`, `ItemCount[count>=2]`), in states, list states, clicks and the other component queries a signal writes, and in recognition over a record. A missing property satisfies only `!=` (and not `!=""`: sightmap omits an empty property); the orderings compare as numbers when both sides are numbers and as strings otherwise, so ISO dates order. A capture under one of them reads and can't bind. sightkick's own tool manifests refuse them (the in-page runtime knows only `=`, `^=`, `*=`). Needs a sightmap whose query grammar has them.
