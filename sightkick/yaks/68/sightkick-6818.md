---
id: sightkick-6818
title: Rename returns.extract -> returns.value (symmetry with list; match IR kind)
status: shorn
type: task
priority: 2
created: '2026-09-01T16:26:51Z'
tags:
- generator
---

returns.extract yields a scalar but reads as a verb next to the shape-noun 'list', and the IR kind is already 'value'. Rename the manifest key extract: -> value: and the Go ExtractRef -> ValueRef / ReturnDef.Extract -> Value. Manifest-only: the compiled IR (Return{kind,query,extractor}) is unchanged, so goldens/burrito IR stay byte-identical. Migrate the 3 example manifests. Forward-compatible with the recursive-projection unification (value|object|list).
