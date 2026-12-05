---
id: sightkick-6c64
title: Per-tool same-page idempotency guards
status: shorn
type: task
priority: 2
created: '2026-08-30T18:49:15Z'
parent: sightkick-9a2f
tags:
- generator
- runtime
---

Replace per-stage guards with per-tool same-page guards (present/absent check): a mutating tool can no-op/report if its effect is already applied (e.g. already booked). Fits the atomic model.

#### 2026-08-30T20:29:31Z

DONE + live-verified. Per-tool idempotency guards (Guard{kind:present|absent, locators, where}) land in IR (ir.go/ir.ts) + Tool.guard; runtime executor.guardHolds() skips steps when the guard holds, returning current state + skipped:true + message. Generator emits guards for select_flight (present .selection where flight=={{flight_id}}) and book (present .booking-confirmation). Runtime test 'mutating flow' asserts 2nd select/book are skipped; 21 runtime tests + Go all green. Search SPA demo renders select buttons + selection area + book + confirmation, panel wired for select_flight/book. Live via sightmap browser: select_flight f1 -> value+book-guidance; repeat -> skipped; book -> BK-F1; repeat -> skipped; DOM shows .selection[data-selected=f1] + .booking-confirmation[data-ref=BK-F1]. set_sort fold-in returns reordered list in one call.