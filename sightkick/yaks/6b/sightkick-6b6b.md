---
id: sightkick-6b6b
title: 'Focus-gated widgets: enable CDP focus emulation so the driver can operate unfocused pages (root-caused on JB fare calendar)'
status: hairy
type: task
priority: 2
created: '2026-09-15T02:29:49Z'
tags:
- sightmap
- sightkick
- driver
---

#### 2026-09-15T02:30:10Z

*Joel Webber*

RESEARCH: JB fare calendar (react-aria DateField -> DayCell) opens on FOCUS of the field, gated on document.hasFocus() (page must hold OS focus). NOT isTrusted, NOT transient user activation. Proof via watchOpen instrumentation: a click with isActive=true but hasFocus=false only focuses the input (no open); the calendar opens on a focusin with hasFocus=true, isActive=false, the instant the page regains OS focus. Page JS cannot force its own OS focus, so an agent/side-panel/headless driver (page not the focused surface) cannot open focus-gated widgets in-page. The host-trusted CDP path works only because Page.bringToFront focuses the page. FIX: enable CDP Emulation.setFocusEmulationEnabled(true) on each page target at attach (what Playwright/Puppeteer do) so document.hasFocus() is always true regardless of OS window focus -> the in-page runtime/agent path can then drive focus-gated widgets. Change lives in sightmap (browser session setup). Also relevant: sightkick runtime dispatchPointerClick was enriched to a faithful hover->press->focus->release sequence (its focus() is the actual open trigger once hasFocus is true) - that lives on branch fix/runtime-resolved-msgs-and-exec-guard, pending an end-to-end re-verify + commit.

#### 2026-09-15T02:38:08Z

*Joel Webber*

IMPLEMENTED + verified (mechanism). sightmap: Emulation.setFocusEmulationEnabled(true) in collector.attachTab (per-tab, at attach) on branch feat/focus-emulation (commit 421b0c5, +changeset). Built to /tmp/smbin/sightmap-focus; symlink /tmp/smbin/sightmap -> sightmap-focus (sightmap-new kept as fallback). Relaunched the JB session via 'env PATH=/tmp/smbin ... sightkick browser' so sightkick execs the new sightmap (sightkick browser shells out to the sightmap CLI). VERIFIED: document.hasFocus()==true (no bringToFront needed), persists across navigation to the booking SPA, no Emulation error logged, and open_date_picker opens the fare calendar via sightmap mcp call. PENDING: definitive proof is the WebMCP-inspector path (page not OS-focused) - user to re-test open_date_picker in the inspector; with emulation the page reports focused regardless of panel focus, so it should now open. Also pending: sightkick enriched dispatchPointerClick (faithful hover->press->focus->release; its focus() is the open trigger) needs an end-to-end re-verify of select_fare/set_passenger/set_dob, then commit on fix/runtime-resolved-msgs-and-exec-guard.

#### 2026-09-15T03:11:08Z

*Joel Webber*

PAYOFF CONFIRMED. User ran the definitive WebMCP-inspector test of open_date_picker (page NOT OS-focused) -> calendar OPENED, proving focus emulation lets an unfocused-surface WebMCP caller open the hasFocus()-gated calendar. Then built + landed search_flights_slowly (sites main e192525): drives the WHOLE home search form incl. both fare-calendar cells via the in-page runtime end to end (JFK->LAX verified -> results with correct from/to/depart/return). Also committed the enriched faithful dispatchPointerClick on sightkick fix/runtime-resolved-msgs-and-exec-guard @ 5e45954 (+changeset faithful-pointer-click), 73 runtime + generator tests pass, ~/go/bin/sightkick reinstalled. focus-emulation change itself committed on sightmap feat/focus-emulation (421b0c5, +changeset, minor). Mechanism + payoff both verified live; branches ready for review/land.