---
id: sightkick-deeb
title: Simplify nextFrame() rAF/timeout race in dom.ts (idempotent resolve; cancel the loser)
status: hairy
type: chore
priority: 3
created: '2026-09-10T16:45:33Z'
depends_on:
- sightkick-a381
tags:
- runtime
source: https://github.com/sightmap/sightkick/pull/27
---

Followup from PR #27 review (the [sightkick-a381](/sightkick/yaks/a3/sightkick-a381.md) rAF-starvation fix). Clint (jurassix) on the nextFrame() rAF/timeout race, flagged on BOTH the canonical source (packages/runtime/src/dom.ts:366) and its generated mirror (generator/runtimebundle/sightkick-runtime.js:216 -- 'same here?'). It is ONE change: edit the canonical dom.ts and regenerate the bundle; never hand-edit the embedded copy.

CURRENT. nextFrame() guards double-resolve with a 'settled' boolean: both arms call done(), which no-ops if already settled. rAF and setTimeout(50) both stay pending; the loser fires later as a harmless no-op.

CLINT'S TWO POINTS:
1. Promise resolve is IDEMPOTENT -- 'we could just call resolve multiple times and subsequent calls get ignored.' So the 'settled' flag is redundant; both arms could pass resolve directly.
2. Gemini's version additionally CANCELS the loser, which is tidier:
   const done = () => { if (rafId) cancelAnimationFrame(rafId); if (timeoutId) clearTimeout(timeoutId); resolve(); };
   rafId = requestAnimationFrame(done); timeoutId = setTimeout(done, 50);

ASSESSMENT. Sound, but it is HYGIENE, not a bug -- current behavior is already correct. Wins: fewer moving parts (lean on resolve idempotency), and cancelling the loser stops each healthy rAF frame from leaving a pending 50ms timer (self-clearing today, but the settle loop calls nextFrame repeatedly, so cancellation is cleaner). Combining both (cancel + rely on idempotency) is belt-and-suspenders safe: single-threaded, so whichever done() runs first cancels the other before yielding. MUST preserve the never-hang-under-starvation property -- only cancel the timer when rAF actually WON, so the timer still fires when rAF is starved (the whole point of a381). Update the doc comment line 'the loser is a harmless no-op' -> 'the loser is cancelled.'

DONE = canonical dom.ts nextFrame() simplified per above; bundle rebuilt + embedded copy re-synced (pnpm --filter @sightkick/runtime build; cd generator && go generate ./runtimebundle/...); runtime tests green incl the a381 rAF-never-fires regression; generator golden-IR / drift check clean. Prereq: #27 landed (depends_on [sightkick-a381](/sightkick/yaks/a3/sightkick-a381.md)).
