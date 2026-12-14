---
id: sightkick-d658
title: Duration expectations tolerate timer jitter; drop latency min
status: hairy
type: task
priority: 3
created: '2026-12-14T20:42:30Z'
parent: sightkick-ae5a
---

From the preconditions migration (sightkick-33cd): a 2000 ms delay is logged as 1999 ms, so the latency condition gained a min parameter beside ms. Joel's lean (not yet confirmed): 'duration at least' tolerates a few ms of jitter and min goes, so authors never think about it.
