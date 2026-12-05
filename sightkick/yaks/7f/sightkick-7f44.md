---
id: sightkick-7f44
title: sightmap-browser skill assumes --detach/--url but installed CLI (0.25.0) predates them
status: shorn
type: task
priority: 3
created: '2026-09-01T16:51:46Z'
tags:
- eval
- tooling
---

The global sightmap-browser skill documents 'browser start --detach' (script-safe backgrounding) and 'start --url URL', but the installed sightmap CLI is 0.25.0, whose 'start' has neither flag (only -attach/-cdp-port/-chrome-binary/-chrome-flag/-extensions/-headless/-port/-profile/-sightmap-dir; navigate takes a positional URL). Our eval harness works around it by spawning the daemon detached from Node + navigate (version-robust). Resolve by either upgrading the pinned CLI (npm i -g @sightmap/sightmap; go.mod already uses the LIB v0.28.0) or the skill noting a version floor for --detach/--url.

#### 2026-09-01T16:52:59Z

RESOLVED: user upgraded the sightmap CLI to 0.28, which has --detach and --url. Skill and binary now aligned; harness switched to the documented --detach/--url form.

#### 2026-09-03T00:35:35Z

Moot: CLI is now 0.28 (has --detach + positional --url per the sightmap-browser skill). The blocking-daemon / --detach behavior is fully documented in the installed sightmap-browser skill's Session management section, so no sightkick-side note needed.