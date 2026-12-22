---
"@sightmap/sightkick": minor
---

An iOS environment (`platform: ios`) that lists `focus` or `blur` in `causes:` is a resolve error (`resolve.platform-focus`, `resolve.platform-blur`), as listing `hover` already is: a device can't move keyboard focus. The environment used to be accepted and each check that drove focus was flagged as unable to run, one report at a time. The authoring skill says so.
