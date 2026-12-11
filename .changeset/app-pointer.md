---
"@sightmap/sightkick": minor
---

An app can keep its design anywhere. A `sightkick.yaml` at the app directory names the tool layer
and, optionally, the corpus (`sightkick: design/sightkick`, `sightmap: design/sightmap`, paths relative
to the file), and every command that takes an app directory (`signals lint|run|check|recognize`,
`build`, `call`, `browser`) reads it. Without the file nothing changes: the `.sightkick/` beside the
app and the `.sightmap/` beside it are still the default, and a layer's own `corpus:` key still wins.
The tools that take a corpus directly (`sightmap browser|device`) are handed the resolved directory.
