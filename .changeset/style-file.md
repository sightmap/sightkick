---
"@sightmap/sightkick": minor
---

The style layer can live outside `.sightkick/`. A `style-file:` key in any `.sightkick/*.yaml`
names the file (a path relative to the `.sightkick/` directory) and `signals lint|check|run` read it
as one more file of the layer, so an app can keep its look with the rest of its design material
(`style-file: ../design/style.yaml`) while signals, fixtures and environments stay in the tool layer.
Without the key nothing changes. An unreadable path is an error (`style.file-missing`).
