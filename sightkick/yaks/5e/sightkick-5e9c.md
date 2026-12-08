---
id: sightkick-5e9c
title: 'Flaky checks under load: sampler races the render after a response'
status: shorn
type: task
priority: 3
created: '2026-12-08T16:36:22Z'
parent: sightkick-ae5a
---

Seen across four threads: toggle-both-ways (ItemCount sampled at the old count after the response), clear-then-empty, filters, delete-removes-the-row and planted bug 6 each failed once and passed on rerun, all under load average ~20. Suspect the state sampler races the render after a response: a state element with no within: is read once (dok §13 'read once unless timed'). Find the cause; likely states that follow a response should wait (bounded) like the first state after a navigation. Prove with repeated runs under load.

#### 2026-12-08T20:41:21Z

*signals-design*

Done (d053c05): every state waited for with a 5 s default bound (within: still bounds; hold:/after:/negate: keep meaning); recognizer uses the same window; a check's record is sealed only after named requests are answered and the network is quiet 250 ms. Worker: 3/20 failed before, 0/20 after (twice); planted bugs all caught, bug 1's wrong count still fails. Parent re-check: a remaining filters failure was a real app race (a stale ListTodos response overwrote the newer filter's rows; the check's $flags showed the 'all' list under 'active'); fixed in todo-next (potemkin), then filters 15/15 and full suite 10/10 x2 at load ~25.

#### 2026-12-08T20:41:22Z

*signals-design · kind: move · from: hairy · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn
