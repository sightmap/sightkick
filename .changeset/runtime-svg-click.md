---
"@sightmap/sightkick": patch
---

The runtime's click works on a button whose centre is an SVG icon. It dispatched the press sequence on the deepest element at the target's centre and then called `.click()` on it, which an SVG node doesn't have, so the tool failed with `target.click is not a function`. It now dispatches a click event there instead, which bubbles to the button.
