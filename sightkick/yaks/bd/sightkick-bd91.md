---
id: sightkick-bd91
title: Checks that span environments (act on iOS, observe on web)
status: hairy
type: feature
priority: 3
created: '2026-12-10T23:24:10Z'
parent: sightkick-ae5a
---

A check whose steps run in different environments, e.g. add a todo on iOS, then see it on the web; the shared todo-next server makes it real. Needs a per-step environment (on: on a step or nested signal), a session per environment, and judging over the merged record (the recognizer already reads a merged Record). A good test of whether signals are platform-neutral.
