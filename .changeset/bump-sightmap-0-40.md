---
"@sightmap/sightkick": minor
---

Read corpora written for sightmap v0.40: the generator now depends on `github.com/sightmap/sightmap/go` v0.40.0 (was v0.32.0).

Component properties may use the SEP-0017 object form — `extract: { from: dom.text }`, `{ from: dom.attr, path: NAME }`, `{ from: dom.raw_text }`, `{ from: component, path: Child.prop }`, `{ from: component.exists, path: Child }` — as well as the deprecated string forms (`text`, `attr=NAME`, `exists:PATH`, `PATH.prop`, raw CSS descendant selectors), which still compile exactly as before. Both are read through the sightmap library; the IR is unchanged. A directive the IR cannot express yet (`pattern`, `join`, `Name[]` paths, `from: dom.state`) is now a compile error instead of being silently ignored.
