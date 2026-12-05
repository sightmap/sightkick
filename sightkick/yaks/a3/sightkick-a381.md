---
id: sightkick-a381
title: 'runtime clickElement: settle loop hangs forever when requestAnimationFrame is starved (throttled/wedged renderer)'
status: hairy
type: bug
priority: 3
created: '2026-09-09T03:43:22Z'
tags:
- runtime
---

Follow-up gap in the async settle loop added by sightkick-6e12/2bf4. clickElement's hit-test retry loop does 'await nextFrame()', and nextFrame() resolves ONLY via requestAnimationFrame in a real browser (its setTimeout(16) branch is a no-rAF test fallback). The 300ms deadline is only checked AFTER a frame fires, so when rAF is starved (backgrounded/throttled tab, or a wedged SPA renderer) the await never resolves, the deadline is never reached, and the tool promise HANGS FOREVER. Every other step is bounded (waitFor throws at 5s), so this is the only unbounded path. Surfaced driving jetblue set_passenger (Title option click): confirmed live that requestAnimationFrame fired 0x in 2s while the tool hung, with evals/setTimeout still working (rAF specifically starved). Intermittent because it depends on the renderer's paint state (set_dob worked when rAF was firing). Fix: make nextFrame() race rAF with a short setTimeout fallback (or drive the loop off a wall-clock deadline checked independent of frames) so the existing node-dispatch fallback always fires. Below-fold options (Title/Gender/DOB/State/phone Country) take the scrollIntoView->settle path, so they're the exposed surface. Add a click.test.ts case that stubs rAF to never fire and asserts clickElement resolves.

#### 2026-09-09T03:54:38Z

*Joel Webber*

FIX IMPLEMENTED + LIVE-VALIDATED (branch fix/click-raf-starvation, stacked on feat/raw-text-runtime; commit e2136c6). nextFrame() now races rAF with setTimeout(50ms) so the settle loop honors its 300ms deadline even when rAF never fires; healthy rAF still wins. click.test.ts regression (stub rAF to no-op) + 51 runtime tests green; bundle rebuilt + embedded copy synced; generator tests green; changeset (patch). LIVE PROOF on jetblue checkout under CONFIRMED rAF starvation (requestAnimationFrame fired 0x in 1.5s): set_passenger, which HUNG FOREVER before, now completes in 5.57s with ALL fields set incl the Title dropdown ('Mrs') that was the hang site. set_contact_info completes ok:true (bounded, no infinite hang). continue_checkout_step returns in 1.03s. RESIDUAL (separate, pre-existing 6e12 territory, NOT the hang): under heavy starvation a below-fold option (State) may not COMMIT -- the settle loop can't get a paint frame to hit-test, falls back to node dispatch which no-ops the inner-child; and tools are slow (set_contact_info ~149s in a badly-wedged renderer). The hang itself is fixed. Ready for PR (stacked on #26). NOT yet pushed.