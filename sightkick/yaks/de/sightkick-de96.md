---
id: sightkick-de96
title: Background orchestrator + Job store (durable resume)
status: dead
type: task
priority: 2
created: '2026-08-29T16:51:07Z'
parent: sightkick-03cb
depends_on:
- sightkick-9442
- sightkick-29ab
tags:
- extension
---

The durable orchestrator in the extension background SW: tool catalog + per-origin provisioning + the Job state machine; persists Job records in chrome.storage.session so they survive SW suspension and navigations. Correlates documents to jobs by tabId + navigation epoch; decides resume/retry/abort with view-aware, actionable errors. Depends on the resumable state machine and StateStore.
