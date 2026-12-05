---
id: sightkick-e05f
title: 'Runtime fill upgrade: focus + realistic keystroke typing + combobox open-nudge (unblocks search_flights airports)'
status: shorn
type: feature
priority: 2
created: '2026-09-02T16:23:52Z'
tags:
- runtime
---

Per [sightkick-5325](/sightkick/yaks/53/sightkick-5325.md) live probe: the current runtime fill (setNativeValue: native value set + one-shot plain 'input'/'change' Event, NO focus) is reverted by react-aria's controlled combobox and never opens/filters the airport list — the root cause of Gemini's search_flights failure. Proven fix (fully main-world, untrusted): (1) el.focus() first; (2) type PER-CHARACTER: keydown + incremental native value set + InputEvent('input',{inputType:'insertText',data:c}) + keyup; (3) for role=combobox, poll for [role=option]; if none appear, dispatch an ArrowDown keydown (react-aria's open-menu key) and re-poll. Option selection then uses the existing pointer-seq clickElement (works). Keep plain-input fast-path for non-combobox fields, or apply focus+keystroke universally (safe for normal inputs). Land in packages/runtime/src/dom.ts (setNativeValue/new typeInto) + executor.ts fill step; add runtime tests; then rebuild the extension and re-verify the REAL compiled search_flights tool end-to-end (JFK->LAX). Unblocks jetblue search_flights airports; general win for any react-aria combobox site. Ref: [sightkick-5325](/sightkick/yaks/53/sightkick-5325.md) (finding), [sightkick-d408](/sightkick/yaks/d4/sightkick-d408.md) (the sibling click fix f87003b).

#### 2026-09-02T16:36:19Z

CORE FIX LANDED + unit-verified. dom.ts: added typeInto (focus + per-char keydown/InputEvent(insertText)/keyup from empty + trailing ArrowDown for role=combobox); refactored native setter onto setElementValue; kept setNativeValue as the one-shot form. executor.ts fill step -> typeInto. New test/dom.test.ts. Full runtime suite 36/36 green (incl. add_todo fill on the todo fixture) + typecheck clean.
REMAINING to close (live re-verify of the COMPILED search_flights): (1) RACE — the airport listbox renders async after typing but the executor runs steps synchronously, so the immediate option-click will miss the AirportOption (I needed sleeps/polling in the manual drive). Fix: author a waitFor on AirportOption before each airport option-click in the jetblue.com webmcp.tools.yaml + recompile the IR. (2) Rebuild runtime+extension and RELOAD the extension in the browser (disrupts the running session), then run search_flights end-to-end JFK->LAX. Both deferred pending browser availability.

#### 2026-09-02T16:40:33Z

LIVE-VERIFIED via the REAL compiled search_flights (rebuilt extension reloaded). Ran Gemini's exact ATL->LGA: the tool now CLEARS BOTH AIRPORTS (OriginInput='Atlanta, GA (ATL)', DestinationInput='New York, NY (LGA)') — the reported bug ('click: no element for AirportOption') is GONE. Failure moved to the date step (waitFor timed out on button.aspect-square = the trusted-gated calendar), which is the known, deliberately-backburnered limitation ([sightkick-6696](/sightkick/yaks/66/sightkick-6696.md)), NOT this fix. Shipped: dom.ts typeInto + executor fill; corpus wait_for on AirportOption (From+To) in webmcp.tools.yaml; recompiled jetblue.ir.json; runtime suite 36/36 + typecheck green. Airport fill fix COMPLETE.