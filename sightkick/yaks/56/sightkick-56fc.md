---
id: sightkick-56fc
title: Register jetblue.com corpus in the extension for live-site injection testing
status: shorn
type: task
priority: 3
created: '2026-09-01T23:34:25Z'
parent: sightkick-03cb
tags:
- extension
---

Add the jetblue.com jetblue.ir.json to the extension as a committed corpus snapshot (like burrito): drop corpora/jetblue.ir.json, add an index.json entry matching https://www.jetblue.com/*, and a build.mjs cp line. Purpose: dogfood live injection into a real third-party site and prove the runtime text-extraction fallback (cabin/flight_no populate at runtime where sightmap's offline snapshot shows blank).

#### 2026-09-01T23:47:53Z

Registered jetblue corpus (corpora/jetblue.ir.json + index.json match https://www.jetblue.com/* + build.mjs cp). Loaded via 'sightmap browser start --extensions .../dist' alongside the overlay; __sightkick_host reports corpus=jetblue on the live site. This is what surfaced the Comp.prop generator bug (see the generator-fix yak).