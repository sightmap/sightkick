---
id: sightkick-e1ce
title: Cart PriceSummary/ContinueButton matches hidden mobile duplicate
status: shorn
type: bug
priority: 3
created: '2026-09-02T04:36:52Z'
tags:
- authoring
---

jetblue Cart: cb-price-summary matches 2 (desktop + responsive mobile duplicate); the mobile one is display:hidden (rect 0,0). The PriceSummary component + its ContinueButton child therefore match both, and continue_to_checkout's 'click ContinueButton' resolves first-in-document-order — risks clicking the HIDDEN mobile button (no-op). Surfaced driving continue_to_checkout manually (had to filter offsetParent to get the visible one). Fix: scope PriceSummary to the visible/desktop instance (e.g. exclude cb-price-summary-mobile, or a not(hidden) discriminator), and/or the runtime resolveQuery should prefer visible matches for click/fill targets. Forcing-function catch from the tool buildout.

#### 2026-09-02T04:48:10Z

FIXED runtime-side: executor action target() now prefers the first visible match (isActionable: offsetParent + non-zero rect), fallback to matches[0] keeps happy-dom tests green. General fix for the responsive-duplicate class, not just cart. 33 runtime tests pass. Committed. (Corpus-side scoping of PriceSummary not needed given the runtime fix.)