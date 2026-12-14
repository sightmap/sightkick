---
"@sightmap/sightkick": minor
---

`sightkick signals check APP --capture FILE [--capture FILE ...] [--json]` judges an app's checks
over **captured sessions** where a person did the driving: a natural experiment. For every check
it finds each occurrence of what the person did, judges the `given:` where it started, requires
the `condition:` to have occurred, and judges the drive, `expect:` and `without:`; it reports per
check the instances found across the captures, how many passed, failed or couldn't be judged and
why, what each `given:` bound, a failure's evidence, and "no natural instance" (not a failure)
for a check whose drive or condition never occurred. Exits non-zero only when an instance fails.

A capture may now carry `coverage`, the intervals in which its `samples` are a complete
change-driven timeline (what `sightmap browser watch` produces). Over such a capture the
recognizer reads a state as held from its sample to the next, recognizes `appear:` and `vanish:`
as transitions between consecutive samples, judges a negated state and a state inside `without:`
over an interval, and enforces `hold:`. A state the timeline never covered is *unobserved*, never
a pass, and no edge is inferred across a gap or a replaced document. A capture without
`coverage` is judged as before. See `docs/capture-format.md`.
