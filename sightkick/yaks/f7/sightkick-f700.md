---
id: sightkick-f700
title: 'Inverter and CLI driver: derive procedures from signals and run them'
status: shorn
type: task
priority: 3
created: '2026-12-07T19:14:24Z'
parent: sightkick-ae5a
depends_on:
- sightkick-2538
---

Derive a procedure from a signal per the dok's inversion table (parameters, results, reads, expectations, policy), and run it through sightmap browser step by step (a backend, not the format). Actionability waits are the driver's. Proven on todo first.

#### 2026-12-08T02:15:31Z

*signals-design*

Done and pushed (881dbfc): 'sightkick signals run' interprets a signal (policy first) against a live sightmap browser session; acts via the CLI, checks states with expect/get, reads responses and console from the daemon's devtools log with a cursor; scenarios armed by URL; reads, pinned reads, results bound. 7/8 todo-next signals pass live, AddFails fails as expected (app bug, Q5). Rules settled in dok §13. Re-verified 4 runs live from the parent thread (AddTodo, pinned-read ToggleTodo, ChooseFilter, AddFails fails). Gaps: daemon network props omit url.query/:id; no input value in get; navigate --settle hides transient states; disabled click exits 0; daemon log once stopped growing; no appear/vanish edges.

#### 2026-12-08T02:15:32Z

*signals-design · kind: move · from: hairy · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn
