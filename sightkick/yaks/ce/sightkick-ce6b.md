---
id: sightkick-ce6b
title: 'Coverage lint: every value, request outcome, component and signal is reached by a check or marked out of scope'
status: shaving
type: task
priority: 3
created: '2026-12-08T22:34:09Z'
parent: sightkick-ae5a
---

The spec is open-world, so a builder fills silence by inventing (todo-next rebuild: invented ListStatus=error, unspecified failure for load/toggle/delete, unchecked list order, undriven DeleteTodo). Lint over corpus x signals x checks: report signals no check drives, any: branches no check pins, components no signal reads, requests without a failure outcome, and (once sightmap declares value sets) declared values no check sees and values a check sees that aren't declared. Each can be marked out of scope explicitly. Prove on todo-next: lint flags the rebuild's gaps on the pre-fix design.

#### 2026-12-08T22:43:02Z

*signals-design · kind: move · from: hairy · to: shaving · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAKrZr5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving
