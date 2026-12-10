---
id: sightkick-254d
title: 'Design: environments throughout signals, procedures and checks'
status: hairy
type: feature
priority: 3
created: '2026-12-10T23:24:09Z'
parent: sightkick-ae5a
---

Signals reference corpus names (AddTodo -> input: NewTodoField), so one signal and check run on every platform when names match (todo-next: 16/16 on web and iOS). Think through what happens when environments need different structures: names that don't match, a behaviour performed differently (hover vs long-press, swipe-to-delete vs a button), or a different signal and check altogether. Options to weigh: per-environment branches inside a signal, per-environment signal variants under one name, environment-scoped checks, and what lint reports. Depends on the sightmap design for platform-specific definitions (sightmap-e0f2).

#### 2026-12-10T23:24:29Z

*signals-design*

Depends on the sightmap design for platform-specific definitions: sightmap-e0f2.
