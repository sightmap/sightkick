---
id: sightkick-d408
title: Runtime click can't open trusted-click / pointer-gated components (react-aria date picker)
status: hairy
type: bug
priority: 2
created: '2026-09-02T03:30:17Z'
tags:
- runtime
---

Dogfooding jetblue search_flights: after the b194 label fix, DateInput[text=Depart] resolves and the tool clicks it, but the fare calendar never opens (wait_for DayCell times out at 8s). Root cause: executor.ts click does (el).click() — a synthetic MouseEvent (isTrusted=false). react-aria's usePress opens the picker on pointerdown/pointerup, which .click() doesn't produce; a trusted CDP click (sightmap browser click --x --y = Input.dispatchMouseEvent) DOES open it (confirmed: 668 day cells). Options: (A) dispatch a full pointer+mouse sequence (pointerdown/mousedown/pointerup/mouseup[/click]) to satisfy usePress — but risks DOUBLE-firing for usePress components if we also emit click (open-then-close a toggle), needs testing across todo/search/burrito+jetblue; (B) accept the limit — trusted-click-gated steps need a host-driven CDP click (extension bg / agent), not the MAIN-world runtime (isTrusted can't be forged from page JS); (C) hybrid: pointer sequence with a usePress-aware guard. Decision needed. For now, such flows can be driven manually via trusted CDP clicks to get captures.

#### 2026-09-02T03:44:47Z

EMPIRICAL RESOLUTION. Implemented A/C: runtime click now dispatches a full pointer+mouse sequence (pointerdown/mousedown/pointerup/mouseup + click), commit f87003b — a real general improvement (got the react-aria airport-OPTION clicks through; 33 runtime tests green, no double-fire). BUT it does NOT open the jetblue react-aria DATE PICKER. Decisive test: synthetic focus -> 0 day cells; synthetic pointer sequence -> 0; TRUSTED CDP click (Input.dispatchMouseEvent) -> 668. So this component is USER-ACTIVATION / isTrusted-gated: no main-world page-JS path can open it (focus and pointer events both insufficient). This is the hard ceiling for the standalone <script> install. Remaining = OPTION B: a host-driven trusted-input path (extension via chrome.debugger+CDP Input, or the runtime emits a 'needs trusted click' step the agent/host fulfills via CDP). Reframe this yak as the B design/decision. A/C is the baseline; B is required for the trusted-gated class.

#### 2026-09-02T13:45:26Z

AIRPORT COMBOBOX = SAME WALL, second widget class. Dogfooding Gemini's failing search_flights (ATL->LGA): reproduced the tool's exact error 'click: no element for [... AirportOption]' by calling it directly via document.modelContext.executeTool on the page. Root cause is the trusted-input wall again, but the gate is trusted TYPING not clicking: OriginInput/DestinationInput are react-aria comboboxes whose suggestion listbox (AirportPopover/AirportListbox/AirportOption) renders ONLY after a TRUSTED keydown sequence. Page-JS fill (setNativeValue + 'input' event) sets the field text but opens 0 options -> the tool's next click finds no AirportOption. Decisive live test: synthetic fill -> 0 options; host-trusted 'sightmap browser fill OriginInput BOS' (CDP Input.dispatchKeyEvent) -> 13 options incl BOS, then click AirportOption[code=BOS] canonicalizes to 'Boston, MA (BOS)'. Note: the f87003b pointer-sequence fix already gets the airport OPTION click through; what page-JS still can't do is TYPE the trusted keys that open the listbox. So OPTION B (host-driven trusted INPUT) must cover Input.dispatchKeyEvent for text entry, not just dispatchMouseEvent for clicks. Landmine documented in jetblue .sightmap home.yaml OriginDestination + AirportPopover memory.

#### 2026-09-02T14:03:38Z

The general fix for this trusted-input wall is now tracked in the new umbrella [sightkick-6696](/sightkick/yaks/66/sightkick-6696.md) (flag in-process-undrivable interactions in sightmap + host round-trip). This yak remains the empirical finding/root-cause; [sightkick-6696](/sightkick/yaks/66/sightkick-6696.md) owns the architecture.