---
id: sightkick-6696
title: 'Trusted-input actuation: flag in-process-undrivable interactions + host round-trip'
status: dead
type: epic
priority: 5
created: '2026-09-02T14:02:48Z'
tags:
- runtime
---

Umbrella (sightkick herd, local-only) for handling interactions that CANNOT be driven from page JS because the browser gates them on unforgeable input primitives (isTrusted and/or transient user activation). Surfaced by the jetblue build: the react-aria date picker ([sightkick-d408](/sightkick/yaks/d4/sightkick-d408.md)) and origin/destination airport comboboxes both open ONLY on trusted input; sightkick's in-page runtime (and thus a compiled WebMCP tool like search_flights) cannot cross this. Verified live: page-JS fill -> 0 airport options; trusted CDP fill -> 13. Same wall as the date picker.

Design (see thread): (1) PREFER main-world by default; a bounded minority of interactions are genuinely ungated-only. (2) A per-(component x operation) sightmap annotation marks an interaction as needing trusted/host actuation (spec change lands in the sightmap repo/herd). (3) The sightkick compiler reads the flag and emits a host-routed actuation step. (4) A host round-trip fulfills it: in-page runtime -> content script -> background chrome.debugger -> Input.dispatch{Mouse,Key}Event (trusted). Harness-only: needs our extension present; the scriptless first-party <script> install cannot do gated steps (first-party remedy = fix the UI or expose an inside-out handler). (5) The flag doubles as a punchlist of 'UI fixes to be fully drivable'.

Constraints confirmed: isTrusted + user activation are unforgeable from page JS (by design). chrome.debugger trusted injection forces the 'extension is debugging' banner in stock Chrome (no supported suppression). Alternatives on the table: browser-native WebMCP executor (may actuate with UA trust, no banner — probe); for pure automation, CDP via 'sightmap browser' already works and needs no round-trip.

Scope: sightkick ACTUATION only; session review/reading is unaffected. Origin/finding: [sightkick-d408](/sightkick/yaks/d4/sightkick-d408.md). Jetblue consumer: the jetblue build (tracked in the sites yak farm; no cross-repo refs).

#### 2026-09-02T14:34:38Z

Heads-up from [sightkick-5325](/sightkick/yaks/53/sightkick-5325.md) code read (pre-live-probe): the airport/date failures may be FOCUS or TARGETING bugs in the runtime's fill/click (neither focuses the element; click dispatches on the matched wrapper, not the inner react-aria trigger), NOT the isTrusted wall. If so the genuinely-trusted set shrinks toward just the date-picker (or near-zero) and much of this becomes a runtime fill/click upgrade rather than a host round-trip. Pending live probe. Keep the round-trip design, but size it AFTER 5325.

#### 2026-09-02T16:24:16Z

SCOPE SHRINKING (good). [sightkick-5325](/sightkick/yaks/53/sightkick-5325.md) done: airports are main-world-drivable (fix = [sightkick-e05f](/sightkick/yaks/e0/sightkick-e05f.md)), NOT trusted-gated. The remaining trusted-round-trip candidate is ONLY the date picker, and even that is unconfirmed — pending the H-target probe (pointer seq on the inner trigger, tracked jetblue-side in the sites yak farm). If H-target also works, this entire umbrella may reduce to 'nothing genuinely needs the round-trip; fix the runtime fill/click targeting instead.' Do the H-target probe before building the compiler([sightkick-4360](/sightkick/yaks/43/sightkick-4360.md))/mechanism([sightkick-6b09](/sightkick/yaks/6b/sightkick-6b09.md)).

#### 2026-09-02T16:32:00Z

CONFIRMED + BACKBURNERED (priority->5). Live classification complete: the ONLY genuinely trusted/user-activation-gated interaction is the date-picker OPEN (668 trusted vs 0 every main-world path). Airports were a runtime fill bug, fixed main-world ([sightkick-e05f](/sightkick/yaks/e0/sightkick-e05f.md)). We do NOT need the round-trip for the reported bug or for exploration (trusted CDP works); search_flights can sidestep dates via the results URL. Keep this as design-of-record for a host round-trip IF we later want unaided in-page driving of genuinely-gated widgets; low-pri until then.

#### 2026-09-02T16:54:56Z

Further validated as backburner: search_flights now completes WITHOUT any trusted round-trip by deep-linking past the gated date picker (goto op; the jetblue-side sidestep is tracked in the sites yak farm). So the date-picker gate is sidestepped in practice; the host round-trip remains only-if-we-ever-need full-fidelity driving of the visible gated widgets.