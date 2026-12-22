---
"@sightmap/sightkick": minor
---

**`hold:` is judged over a record of reads.** It was refused unless the record carried coverage (a `browser watch` timeline), so a driven check could never use it. A driven record is polled, so a hold (positive, or a negated state "not there for 500ms") is judged where the reads over its window are close enough to stand for it. Fewer or sparser reads are *unobserved*, never a pass. Dense records are judged as before.
