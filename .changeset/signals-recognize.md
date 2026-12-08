---
"@sightmap/sightkick": minor
---

Add `sightkick signals recognize <app-dir> (--record FILE | --capture FILE) [signals...] [--json]`: find the app's signals in a recorded session, with no browser and no driving. It reports each signal's matches (the events each spans, its time span, what it yielded) or, for a signal the matcher doesn't cover (`rep:`, `appear:`/`vanish:`, `hold:`, ...), that it is not recognizable and why, never a loose match; a signal whose states the record never sampled is reported as unobserved.

The input is either a `Record` (the matcher's own input) or a capture: the actions a person took, the session daemon's network and console logs as it returned them, and samples of the page. `signals recognize --watches` prints the reads a recorder must sample. `signals check --json` now includes each check's `record` (drive steps' events, network and console entries, samples, with real timestamps), so a check's run can be recognized again later or replayed.
