---
"@sightmap/sightkick": minor
---

`focus: QUERY` and `blur: QUERY` are caused events: the driver gives the element keyboard focus (`sightmap browser focus`), or moves focus off it (`browser blur`), after the usual wait for it to be actionable. A record carries them as actions, so they are recognized like a click, and a capture (`docs/capture-format.md`) may carry `focus` and `blur` actions. An environment lists them under `causes:` / `observes:`; a device environment can't move focus. Where the focus *is* is a component property: sightmap's `dom.state: focused` (a corpus declares `focused` and a state says `Field[focused=true]`). A state written right before one is read at the instant of the action, as before a click, and a navigation the page made on its own just before it is recorded before it.
