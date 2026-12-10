---
id: sightkick-084c
title: Device backend for signals run and check (iOS first)
status: shorn
type: task
priority: 3
created: '2026-12-08T22:34:12Z'
parent: sightkick-ae5a
---

Drive signals against a native app through sightmap device: caused events, state expectations, response and console reads, scenario arming. Same corpus and signals as the web app, with an iOS binding mapping corpus names to accessibility identifiers. Also proves sightmap device is enough to build and instrument a real app. Depends on a todo-next iOS app (potemkin).

#### 2026-12-09T22:37:57Z

*signals-design · kind: move · from: hairy · to: shaving · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAKywcJIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-10T00:44:13Z

*signals-design*

Device backend pushed (2e15ced, origin and local): DeviceBackend over sightmap device, platform: ios environments, signals check --on, StatusSkip from the environment lint. 16/16 behaviour checks pass on iOS (potemkin-1dfe). Design in dok section 17.

#### 2026-12-10T00:44:14Z

*signals-design · kind: move · from: shaving · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAKywcJIBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
