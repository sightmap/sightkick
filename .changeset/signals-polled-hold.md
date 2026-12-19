---
"@sightmap/sightkick": minor
---

**`hold:` is judged over a record of reads.** It was refused unless the record carried coverage (a `browser watch` timeline), so a driven check could never use it. A driven record is polled, so a hold (positive, or a negated state "not there for 500ms") holds when the reads over its window are close enough to stand for it: at least two inside it, none further than 500 ms apart, the record reaching its end, and every read satisfying the state. Fewer or sparser reads are *unobserved*, never a pass; a state shorter than the gap can be missed, as it can by the driver's own `--for`. After the drive the checker reads the states that must hold, and only those, through the longest hold. A pattern with no events (the settled page) has held through the time before the last read. Dense records are judged as before.
