---
"@sightmap/sightkick": minor
---

A check's `expect:` is **watched for as long as it says the app may take**. The settle that ends a drive stops at two equal reads and 250 ms of network quiet, which can fall between two things the app does (it asks the server five times, a second apart, and shows its answer after the fifth). The checker now goes on sampling, counted from the end of the drive, until the time the expectation allows has run out or the expectation already holds in what it has recorded, whichever is first. That time is the sum of a sequence's `within:` windows (each runs from the element before it), the longest arm of a `one:` or `any:`, and the last poll lands on the deadline instead of stopping short of it. A check with no `within:` settles as before.

A pattern with **no events whose states carry `within:` or `after:`** is a sequence in time and is read as one: from the first instant every query it watches has been read, each state waited for from the one before. It used to be a conjunction on the settled page (`loading` within 1s, then `none` within 8s asked for both at once), which no page satisfies. For a check, that sequence starts at the end of the drive, not at the first read the sampler took while the drive ran; a standalone recognition (a capture) keeps starting at the first read. A state-only pattern with no timing is unchanged.
