---
id: sightkick-b686
title: Remove journey executor + StateStore; atomic-tools baseline
status: shorn
type: task
priority: 1
created: '2026-08-30T18:49:14Z'
parent: sightkick-b60e
tags:
- runtime
- generator
---

Slice 1 of the guidance-model inversion. Delete: runtime journey.ts executor, state.ts, journey/state tests, journey wiring in boot; generator journey compilation + IR Journey/Stage/Guard structs + signup example/tests + signup demo. Simplify boot to register ir.tools only; trim serve/build. Keep todo end-to-end green. Leaves a clean atomic-tools baseline to build guidance on.

#### 2026-08-30T18:54:08Z

DONE. Removed runtime journey.ts/state.ts + journey tests + journey wiring in boot (now registers ir.tools only; mode renamed direct|injected = provenance only). Removed generator journey compilation + IR Journey/Stage/Guard + manifest journey types + navigate via + signup example/golden/tests + signup demo; serve/build trimmed to todo. Runtime IR types + Go IR structs stripped of journeys. All green: go vet/gofmt/test, 16 runtime tests, typecheck; runtime bundle 18.5kb->11.2kb. Clean atomic-tools baseline for the guidance model.