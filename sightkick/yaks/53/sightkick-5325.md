---
id: sightkick-5325
title: 'Spike: classify each gated interaction — truly isTrusted/user-activation, or fixable in-main-world?'
status: dead
type: spike
priority: 2
created: '2026-09-02T14:03:16Z'
parent: sightkick-6696
tags:
- runtime
---

Before treating a widget as trusted-gated, prove it. Probe the airport combobox specifically: does the react-aria list open if we (a) hit React's value tracker correctly via the native setter, (b) dispatch a real keydown/beforeinput (character or ArrowDown) instead of just 'input', or (c) set menuTrigger-equivalent state? Re-confirm the date picker stays ungated even with a full pointer sequence (already strong per [sightkick-d408](/sightkick/yaks/d4/sightkick-d408.md) f87003b). Output: a per-widget-class rule for which bucket (main-world-fixable vs genuinely trusted/activation-gated) so the sightmap flag only marks the true exceptions. Shrinks the round-trip set. See [sightkick-d408](/sightkick/yaks/d4/sightkick-d408.md).

#### 2026-09-02T14:34:38Z

CODE READ (no browser touched — demo in progress). Runtime actuation is packages/runtime/src/{executor.ts,dom.ts}. Exact current behavior:
- fill = setNativeValue(el,v): native value-setter (correct React tracker) + dispatch Event('input',{bubbles}) + Event('change',{bubbles}). It does NOT focus el, does NOT dispatch any keyboard/beforeinput events, and 'input' is a plain Event (no inputType/data).
- click = clickElement(el): pointerdown/mousedown/pointerup/mouseup (PointerEvent, pointerType mouse) + el.click(), dispatched ON THE MATCHED ELEMENT. It does NOT focus el.

TWO MUNDANE, MAIN-WORLD-FIXABLE HYPOTHESES that could explain BOTH failures without trust:
- H-focus: neither fill nor a synthetic click focuses an <input> (only trusted activation / explicit .focus() moves focus). react-aria useComboBox opens the listbox on input ONLY while focused -> our unfocused value-set is ignored -> 0 airport options. Predicts: el.focus() before setNativeValue opens it.
- H-target: click dispatches on the sightmap-matched node (e.g. DateField wrapper .group/text-field), but react-aria's press handler is bound to an inner button; a synthetic event on the wrapper never reaches it (events bubble UP). A trusted CDP click hit-tests to the topmost inner node at coords, which is why trusted@coords opened the calendar but synthetic@wrapper didn't. Predicts: dispatch the pointer seq on the inner [role=button]/<button>, not the wrapper.
- H-keys (fallback): combobox needs real KeyboardEvents (keydown/keyup) and/or an InputEvent with inputType:insertText, not a plain 'input' Event.

If H-focus or H-target holds, airports (and maybe the date picker) come OFF the trusted list and instead become a runtime fill/click UPGRADE (focus-first; target the inner trigger; real key/InputEvents). Only interactions that fail ALL recipes stay genuinely trusted/activation-gated (isTrusted + user activation are the only unforgeable bits).

STAGED LIVE PROBE (run via 'sightmap browser eval' = page-context, UNTRUSTED = faithful to the in-page runtime; NOT the trusted CDP path). Airport target: div:has(> input[name=from]) input[role=combobox]. Pass metric: count of div.w-96:has([role=listbox]:is([aria-label=From],[aria-label=To])) [role=option] > 0. Reload page between recipes for fresh react-aria state. Recipe ladder, cheapest first:
 R0 reproduce tool: synthetic pointer-seq click (no focus) + setNativeValue('BOS')  [expect 0]
 R1 +focus: el.focus(); setNativeValue('BOS')
 R2 +focus +trailing keys: el.focus(); keydown; setNativeValue('BOS'); InputEvent('input',{inputType:insertText,data:'S',bubbles}); keyup
 R3 +focus +per-char: el.focus(); for c of 'BOS' { keydown(c); set value incrementally; InputEvent insertText; keyup }
Date target: also try dispatching the pointer seq on the INNER trigger button of DateField, not the wrapper; pass = DayCell count > 0.
First passing recipe = the minimal main-world fix. DEFERRED until the demo browser is free (probe mutates the page).

#### 2026-09-02T16:23:52Z

RESOLVED via live probe (page-context eval = untrusted, faithful to the in-page runtime). The airport comboboxes are MAIN-WORLD-DRIVABLE — they do NOT need the trusted round-trip. Findings:
- R0 (exact tool behavior: synthetic click no-focus + setNativeValue one-shot plain input event): the controlled input REVERTS the native value (el.value stayed 'Boston', not 'JFK'); a stale listbox showed old-value matches. So the tool's real bug was the value never taking, not (only) the list not opening.
- R3 WORKS: el.focus() + per-char (keydown + native value set + InputEvent{inputType:insertText,data} + keyup) makes the value STICK ('JFK') and filters correctly (NYC/ISP/JFK/LGA/EWR...). Fully untrusted.
- Robustness: the 2nd field (To/LAX) did NOT open on typing alone; an ArrowDown keydown (react-aria's canonical open-combobox key) opened it (13 opts incl LAX). So the recipe needs a poll-then-ArrowDown fallback to guarantee the menu opens.
- Option selection via the existing pointer-seq clickElement works (committed 'New York, NY (JFK)' / 'Los Angeles, CA (LAX)').
DROVE THE FULL SEARCH in-page: JFK->LAX Sep 15-22 2026 -> results page (10 FlightCards). H-focus confirmed; H-target (date picker inner-trigger) UNTESTED (dates were prefilled, so I didn't need them). Remedy = a runtime fill upgrade (new feature yak), NOT a host round-trip. Trusted set shrinks to (at most) the date picker, pending H-target.