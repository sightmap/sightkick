---
id: sightkick-35e3
title: 'Generator in Go: consume sightmap lib v0.28.0 -> IR'
status: shorn
type: task
priority: 1
created: '2026-08-29T18:48:48Z'
parent: sightkick-9a2f
tags:
- generator
---

Top-level generator/ Go module. Pin github.com/sightmap/sightmap/go v0.28.0. Load corpus via lib; parse webmcp.tools.yaml; resolve refs; emit same IR JSON (+ JSON Schema). Golden-IR test on examples/todo. Retire the TS generator package.

#### 2026-08-29T18:56:24Z

DONE. generator/ Go module pins sightmap/go v0.28.0 + yaml.v3. sm.Load -> Compile -> IR; view.Components+GlobalComponents merge mirrors ComponentsForURL; ComponentDef.Selectors used as compound locators; SEP-0010 extract grammar -> IR Extractor; compile errors w/ candidates. Same IR JSON as TS slice. Golden + shape + diagnostics tests; vet+gofmt clean. TS generator deleted.