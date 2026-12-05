---
id: sightkick-6e12
title: 'runtime clickElement: below-the-fold dropdown options silently no-op (scroll/hit-test doesn''t land)'
status: shorn
type: bug
priority: 2
created: '2026-09-04T12:41:29Z'
tags:
- runtime
---

Follow-up gap in the clickElement hit-test fix ([sightkick-2bf4](/sightkick/yaks/2b/sightkick-2bf4.md)), surfaced driving jetblue set_contact_info. A jb-select option that renders BELOW the viewport fold (e.g. State='Georgia' at y=1264 with innerHeight~1237; likely long Year + phone-Country lists too) is NOT committed by the runtime click: elementFromPoint(center) returns null for an off-screen point, so clickElement falls back to dispatching on the resolved WRAPPER node (the inner-child problem) -> no commit, and the tool still returns ok:true. A manual el.scrollIntoView({block:'center'}) (Georgia -> y=471, topmost) followed by a TRUSTED CDP click DID commit, so the target is reachable once on-screen. clickElement already calls scrollIntoView when !isInViewport, so either (a) the flyout closes/repositions on the programmatic scroll, (b) the option lives in a fixed/overflow overlay scrollIntoView doesn't bring into the viewport, or (c) a timing gap. Needs live isolation (measure the option rect before/after the runtime's own scroll; is the flyout position:fixed + internally scrollable; does elementFromPoint return the inner child after scroll). Fix so a below-fold option is scrolled fully on-screen before hit-testing (and consider verifying the select actually changed, since ok:true masked the no-op).

#### 2026-09-04T13:02:47Z

FIXED + live-verified. clickElement is now async: after scrollIntoView it retries across animation frames (<=300ms) until document.elementFromPoint(center) resolves into the target's own subtree, then dispatches; falls back to the node on budget expiry. Root cause was a SETTLE RACE (getBoundingClientRect reports the post-scroll position but elementFromPoint returns the pre-settle paint for a few frames, so an immediate hit-test targeted the wrong option). Verified via the runtime (--via webmcp) on live jetblue: DOB Year (long list) and State=Georgia (below the fold) now commit, having failed every prior round. dom.ts + click.test.ts (async) + await in executor; 47 runtime tests pass; bundle rebuilt+embedded. Future nicety: a select tool could read back the trigger text to self-verify (catch rare mid-render false-negatives).

#### 2026-09-05T01:16:25Z

Landed as PR #17 (fix/runtime-hit-tested-click) alongside 2bf4 — same runtime click change (async frame-retry). Base main.