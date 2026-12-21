---
"@sightmap/sightkick": minor
---

A check's `expect:` is **watched for as long as it says the app may take**. The settle that ends a
drive stops at two equal reads and 250 ms of network quiet, which can fall between two things the app
does (it asks the server five times, a second apart, and shows its answer after the fifth). The checker
now goes on sampling until the longest `within:` of the signals it expects has run out, counted from the
end of the drive, or until the expectation already holds in what it has recorded, whichever is first. A
check with no `within:` settles as before.

A pattern with **no events whose states carry `within:` or `after:`** is a sequence in time and is read
as one: from the first instant every query it watches has been read, each state waited for from the one
before. It used to be a conjunction on the settled page (`loading` within 1s, then `none` within 8s asked
for both at once), which no page satisfies. A state-only pattern with no timing is unchanged.

The time an expectation is watched for is the sum of a sequence's windows (each state's `within:` runs from the one before it), not its longest one, and the last poll lands on the deadline instead of stopping short of it. A check's state-only sequence in time starts at the end of the drive, not at the first read the sampler took while it ran; a standalone recognition (a capture) keeps starting at the first read.
