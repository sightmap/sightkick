---
id: sightkick-3ef6
title: sightkick browser --no-start STACKS persisted injections instead of replacing (old runtime clobbers new)
status: shorn
type: bug
priority: 3
created: '2026-09-04T13:02:47Z'
tags:
- runtime
---

Found while debugging jetblue: each 'sightkick browser <dir> --no-start' adds a NEW persisted injection (sightmap browser inject --persist) rather than replacing the prior sightkick one. Across a session 8 accumulated (inj-1..8, spanning 3 runtime generations by byte size). On reload ALL re-fire in document order, so an OLD sync clickElement re-registered AFTER and clobbered the freshly-rebuilt async runtime — silent, looked exactly like 'the fix didn't work' until we removed the stale ids (sightmap browser inject --remove inj-1..7) and kept only the newest. Fix: --no-start should replace the previous sightkick injection (track + remove its inj-id before adding), and/or the sightkick-debug skill should document clearing stale injections between runtime rebuilds.

#### 2026-09-04T16:18:04Z

FIXED + verified. cmd_browser.go: clearPersistedInjections() lists (browser inject --list) and removes (--remove <id>) every persisted script before the --persist, so a (re-)inject REPLACES the runtime+IR instead of stacking. Verified live: repeated '/tmp/sk browser . --no-start' keeps exactly 1 persisted script (inj-8 -> inj-9 -> inj-10, prior cleared each time) instead of accumulating. Generator builds. Best-effort (no session / no inject support -> no-op).

#### 2026-09-05T01:16:25Z

Landed as PR #16 (fix/browser-replace-inject), base main. Changeset: patch.