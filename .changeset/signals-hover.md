---
"@sightmap/sightkick": minor
---

The signal notation has a `hover:` event: `hover: QUERY` moves the pointer over a component and leaves it there, for what a page shows only while something is hovered (a card's quick-add button). It is a caused event like `click:` (same modifiers, a capture in its query is a parameter, an environment drives it when `hover` is in `causes:`, which an iOS environment may not list), the CLI driver performs it with `sightmap browser hover`, and a capture may carry `hover` actions for recognition. A hover a pattern doesn't name doesn't interrupt a drive or end a span the way another click does. `sightmap browser watch` records no actions, so a recorder adds hovers itself; without them a hover-led signal has no natural instance, never a failure.
