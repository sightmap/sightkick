---
id: sightkick-8e33
title: 'Guidance lint: orphan-tool coverage behind an intent marker (or --strict)'
status: hairy
type: task
priority: 3
created: '2026-08-31T21:50:57Z'
tags:
- generator
- eval
---

Deferred from 9206: warn on tools in no journey, but only once intentional standalones can be marked (e.g. a per-tool 'standalone: true' or an entrypoint/leaf concept), or gate it behind a --strict build flag. Today it false-positives on set_sort/set_field/clear_completed.
