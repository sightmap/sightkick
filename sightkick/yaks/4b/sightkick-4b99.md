---
id: sightkick-4b99
title: 'collect: terse fields (outName: property) alongside the mapping form'
status: shorn
type: task
priority: 2
created: '2026-08-31T20:50:08Z'
parent: sightkick-9a2f
tags:
- generator
---

collect fields are verbose: 'item: {property: itemName}'. Support a scalar shorthand 'item: itemName' (output-name -> declared property) via FieldDef.UnmarshalYAML, keeping the mapping form for future per-field richness (f3f8). Author-facing only: compiles to the same IR Field{property,extractor}, so goldens/burrito IR unchanged. Migrate search/todo/burrito manifests.
