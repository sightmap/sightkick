---
"@sightmap/sightkick": patch
---

Signal tools: the already check judges every end state, so a fixed state still pending prevents a skip; tidying after a failure waits out the settle so a debounced save isn't discarded; aliased signal tools never reach the hand-written layer's decoder.
