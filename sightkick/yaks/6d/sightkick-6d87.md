---
id: sightkick-6d87
title: 'Generator: emit journeys (manifest webmcp.tools.yaml -> IR journeys)'
status: shorn
type: task
priority: 1
created: '2026-08-30T01:44:33Z'
parent: sightkick-9a2f
tags:
- generator
---

Extend webmcp.tools.yaml with a journeys: section (params, stages{view,guard,steps}; navigate step gains via: control-to-click). Go: manifest types + IR Journey/Stage/Guard structs (JSON matching the TS mirror) + compiler (resolve stage view, refs, guard present/absent, navigate via). Relax tools-required (allow journey-only manifest). Add examples/signup (2-view corpus + journey), golden signup.ir.json, shape+diagnostic tests. Bonus: a runtime test consuming the generated signup IR.

#### 2026-08-30T01:48:13Z

DONE. webmcp.tools.yaml gained a journeys: section (params, stages{view,guard{present|absent},steps}; navigate step gained via: control-to-click). Go: manifest types (JourneyDef/StageDef/GuardBody/RefBody) + IR Journey/JourneyStage/JourneyGuard structs (JSON == TS mirror) + compileJourney/compileStage/compileGuard; navigate via -> locators; relaxed tools-required (journey-only manifests ok). examples/signup (2-view corpus + journey). Tests: signup golden + shape + unknown-stage-view diagnostic (Go); runtime test drives the GENERATED signup IR across a nav (generator->runtime). All green: go vet/gofmt/test, 23 runtime tests, typecheck. Pipeline closed for standalone.