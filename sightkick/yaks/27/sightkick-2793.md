---
id: sightkick-2793
title: Checks as drive plus judge
status: shorn
type: task
priority: 3
created: '2026-12-07T19:14:25Z'
parent: sightkick-ae5a
depends_on:
- sightkick-f700
---

A check runs a procedure and judges the trace against a signal, with without: over the drive. Proven on todo with planted bugs (each must be caught, none falsely blamed). The dok notes room for extra choice at each layer: signals -> procedures -> tests may each add choices (environment, scenario, policy); settle how.

#### 2026-12-08T05:30:15Z

*signals-design*

Done and pushed (0df9bf9): 'sightkick signals check' drives each check, judges the driven signals' expectations, recognizes expect: in the recorded trace (recognize.go, independent of the drive), and without: over the drive; xfail: on a check. Dok §14. Re-verified from the parent: 3 clean full runs 7 pass + 1 xfail; bug 3 caught by toggle-both-ways only. One clean run earlier failed clear-then-empty once under load (avg ~20); 5 isolated reruns passed: a timing flake to watch.

#### 2026-12-08T05:30:17Z

*signals-design · kind: move · from: hairy · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn
